package pigdsh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxManagedJobs    = 32
	maxJobOutputBytes = 512 * 1024 // 512 KiB per job
	defaultJobTimeout = 10 * time.Minute
	maxJobTimeout     = 30 * time.Minute
)

// JobInfo is the serializable snapshot of a background job.
type JobInfo struct {
	ID        string    `json:"id"`
	Command   string    `json:"command"`
	Workdir   string    `json:"workdir"`
	Status    string    `json:"status"` // running | completed | failed | killed
	ExitCode  int       `json:"exitCode"`
	StartedAt time.Time `json:"startedAt"`
	EndedAt   time.Time `json:"endedAt,omitempty"`
	Truncated bool      `json:"truncated,omitempty"`
}

// JobOutputSnapshot is returned by JobManager.Output.
type JobOutputSnapshot struct {
	Info   JobInfo `json:"info"`
	Output string  `json:"output"`
}

type managedJob struct {
	id        string
	command   string
	workdir   string
	startedAt time.Time

	cmd    *exec.Cmd
	cancel context.CancelFunc
	doneCh chan struct{}

	mu        sync.Mutex
	buf       bytes.Buffer
	truncated bool
	status    string
	exitCode  int
	endedAt   time.Time
}

func (j *managedJob) writeChunk(p []byte) (int, error) {
	origLen := len(p)
	j.mu.Lock()
	defer j.mu.Unlock()
	remain := maxJobOutputBytes - j.buf.Len()
	if remain <= 0 {
		j.truncated = true
		return origLen, nil
	}
	if len(p) > remain {
		_, _ = j.buf.Write(p[:remain])
		j.truncated = true
		return origLen, nil
	}
	_, _ = j.buf.Write(p)
	return origLen, nil
}

type jobBufferWriter struct {
	job *managedJob
}

func (w jobBufferWriter) Write(p []byte) (int, error) {
	return w.job.writeChunk(p)
}

func (j *managedJob) snapshotInfo() JobInfo {
	j.mu.Lock()
	defer j.mu.Unlock()
	return JobInfo{
		ID:        j.id,
		Command:   j.command,
		Workdir:   j.workdir,
		Status:    j.status,
		ExitCode:  j.exitCode,
		StartedAt: j.startedAt,
		EndedAt:   j.endedAt,
		Truncated: j.truncated,
	}
}

func (j *managedJob) snapshotOutput(tailBytes int) JobOutputSnapshot {
	j.mu.Lock()
	defer j.mu.Unlock()
	raw := j.buf.String()
	if tailBytes > 0 && len(raw) > tailBytes {
		raw = raw[len(raw)-tailBytes:]
	}
	return JobOutputSnapshot{
		Info: JobInfo{
			ID:        j.id,
			Command:   j.command,
			Workdir:   j.workdir,
			Status:    j.status,
			ExitCode:  j.exitCode,
			StartedAt: j.startedAt,
			EndedAt:   j.endedAt,
			Truncated: j.truncated,
		},
		Output: raw,
	}
}

// JobManager manages bounded background shell jobs with process-group cleanup.
type JobManager struct {
	mu     sync.RWMutex
	seq    atomic.Int64
	jobs   map[string]*managedJob
	closed bool
}

// NewJobManager constructs a bounded background job manager.
func NewJobManager() *JobManager {
	return &JobManager{
		jobs: make(map[string]*managedJob),
	}
}

// Start launches a background command under context cancellation and process-group isolation.
func (m *JobManager) Start(parent context.Context, workdir, command string, timeout time.Duration) (JobInfo, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return JobInfo{}, errors.New("command must not be empty")
	}
	if timeout <= 0 {
		timeout = defaultJobTimeout
	}
	if timeout > maxJobTimeout {
		timeout = maxJobTimeout
	}
	if parent == nil {
		parent = context.Background()
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return JobInfo{}, errors.New("job manager is shut down")
	}
	if len(m.jobs) >= maxManagedJobs {
		m.evictOldestFinishedLocked()
		if len(m.jobs) >= maxManagedJobs {
			m.mu.Unlock()
			return JobInfo{}, fmt.Errorf("maximum background jobs (%d) reached; kill or wait for existing jobs", maxManagedJobs)
		}
	}
	id := fmt.Sprintf("job-%d", m.seq.Add(1))
	ctx, cancel := context.WithTimeout(parent, timeout)

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd.exe", "/C", command)
	} else {
		shell := "/bin/sh"
		if _, err := os.Stat("/bin/bash"); err == nil {
			shell = "/bin/bash"
		}
		cmd = exec.CommandContext(ctx, shell, "-lc", command)
	}
	if workdir != "" {
		cmd.Dir = workdir
	}
	configureProcGroup(cmd)
	cmd.WaitDelay = 2 * time.Second

	job := &managedJob{
		id:        id,
		command:   command,
		workdir:   workdir,
		startedAt: time.Now().UTC(),
		cmd:       cmd,
		cancel:    cancel,
		doneCh:    make(chan struct{}),
		status:    "running",
	}
	w := jobBufferWriter{job: job}
	cmd.Stdout = w
	cmd.Stderr = w

	if err := cmd.Start(); err != nil {
		cancel()
		m.mu.Unlock()
		return JobInfo{}, fmt.Errorf("failed to start job: %w", err)
	}

	m.jobs[id] = job
	m.mu.Unlock()

	go func() {
		defer close(job.doneCh)
		defer cancel()
		err := cmd.Wait()
		job.mu.Lock()
		job.endedAt = time.Now().UTC()
		if job.status != "killed" {
			if err != nil {
				var exitErr *exec.ExitError
				if errors.As(err, &exitErr) {
					job.exitCode = exitErr.ExitCode()
				} else {
					job.exitCode = 1
				}
				job.status = "failed"
			} else {
				job.exitCode = 0
				job.status = "completed"
			}
		}
		job.mu.Unlock()
	}()

	return job.snapshotInfo(), nil
}

// List returns all tracked jobs sorted newest-first.
func (m *JobManager) List() []JobInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]JobInfo, 0, len(m.jobs))
	for _, j := range m.jobs {
		out = append(out, j.snapshotInfo())
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].StartedAt.After(out[j].StartedAt)
	})
	return out
}

// ActiveCount returns the number of currently running jobs.
func (m *JobManager) ActiveCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	count := 0
	for _, j := range m.jobs {
		j.mu.Lock()
		if j.status == "running" {
			count++
		}
		j.mu.Unlock()
	}
	return count
}

// Output returns the buffered output and status of a job by ID.
func (m *JobManager) Output(id string, tailBytes int) (JobOutputSnapshot, error) {
	m.mu.RLock()
	job, ok := m.jobs[strings.TrimSpace(id)]
	m.mu.RUnlock()
	if !ok {
		return JobOutputSnapshot{}, fmt.Errorf("job %q not found", id)
	}
	return job.snapshotOutput(tailBytes), nil
}

// Kill terminates a running job and its process group.
func (m *JobManager) Kill(id string) (JobInfo, error) {
	m.mu.RLock()
	job, ok := m.jobs[strings.TrimSpace(id)]
	m.mu.RUnlock()
	if !ok {
		return JobInfo{}, fmt.Errorf("job %q not found", id)
	}
	job.mu.Lock()
	if job.status == "running" {
		job.status = "killed"
		job.exitCode = -1
	}
	job.mu.Unlock()

	_ = killProcGroup(job.cmd)
	job.cancel()

	select {
	case <-job.doneCh:
	case <-time.After(2 * time.Second):
	}
	return job.snapshotInfo(), nil
}

// Shutdown kills all running jobs and waits briefly for cleanup.
func (m *JobManager) Shutdown() {
	m.mu.Lock()
	m.closed = true
	jobs := make([]*managedJob, 0, len(m.jobs))
	for _, j := range m.jobs {
		jobs = append(jobs, j)
	}
	m.mu.Unlock()

	for _, j := range jobs {
		j.mu.Lock()
		running := j.status == "running"
		if running {
			j.status = "killed"
			j.exitCode = -1
		}
		j.mu.Unlock()
		if running {
			_ = killProcGroup(j.cmd)
			j.cancel()
		}
	}
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	for _, j := range jobs {
		select {
		case <-j.doneCh:
		case <-deadline.C:
			return
		}
	}
}

func (m *JobManager) evictOldestFinishedLocked() {
	var oldestID string
	var oldestTime time.Time
	for id, j := range m.jobs {
		j.mu.Lock()
		finished := j.status != "running"
		ended := j.endedAt
		j.mu.Unlock()
		if !finished {
			continue
		}
		if oldestID == "" || ended.Before(oldestTime) {
			oldestID = id
			oldestTime = ended
		}
	}
	if oldestID != "" {
		delete(m.jobs, oldestID)
	}
}
