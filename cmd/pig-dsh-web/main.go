package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	pigdsh "github.com/Pi-in-Go/pig-dsh/components/pig-dsh/extensions/pig-dsh"
)

// BridgeSnapshot is served at /api/dsh/state for Piggy / mygo web and desktop shells.
type BridgeSnapshot struct {
	Service    string                  `json:"service"`
	Version    string                  `json:"version"`
	Config     pigdsh.DSHConfig        `json:"config"`
	Goal       pigdsh.GoalState        `json:"goal"`
	Sessions   []pigdsh.SessionSummary `json:"sessions"`
	Generated  string                  `json:"generatedAt"`
	MygoBridge string                  `json:"mygoBridge"`
}

// NewHandler constructs the read-only HTTP bridge handler for DSH Web & Piggy/mygo.
func NewHandler(cwd, homeDir, profile string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"service":"pig-dsh-web"}`+"\n")
	})
	mux.HandleFunc("/api/dsh/state", func(w http.ResponseWriter, _ *http.Request) {
		cfg := pigdsh.LoadDSHConfigWithTrust(cwd, homeDir, profile, false)
		goal := pigdsh.LoadGoalWithTrust(cwd, false)
		ignored := append([]string(nil), cfg.IgnoredProjectSettings...)
		if pigdsh.HasProjectGoal(cwd) {
			ignored = append(ignored, ".dsh-pig/goal.json")
		}
		if len(ignored) > 0 {
			cfg.Warnings = append(cfg.Warnings, fmt.Sprintf("Project is not trusted; ignored project settings (%s). Run /trust and restart to allow them.", strings.Join(ignored, ", ")))
		}
		sessions := pigdsh.DiscoverSessions(cfg.DSHHome, pigdsh.ResolvePigAgentDir(homeDir), "", nil)
		snap := BridgeSnapshot{
			Service:    "pig-dsh-web",
			Version:    "0.1.0",
			Config:     cfg,
			Goal:       goal,
			Sessions:   sessions,
			Generated:  time.Now().UTC().Format(time.RFC3339),
			MygoBridge: "shell/mygoshell + surfacehost (MemoryLinkPair, zero cgo)",
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(snap)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, indexHTML)
	})
	return mux
}

const indexHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width,initial-scale=1" />
  <title>PiG-DSH — DeepSeek Harness Web Bridge</title>
  <style>
    body { font-family: system-ui, -apple-system, sans-serif; background: #0f172a; color: #e2e8f0; margin: 0; padding: 24px; }
    .card { max-width: 820px; margin: 0 auto; background: #1e293b; border: 1px solid #334155; border-radius: 12px; padding: 20px; }
    h1 { margin-top: 0; color: #60a5fa; }
    pre { background: #0b1120; padding: 14px; border-radius: 8px; overflow: auto; font-size: 13px; }
  </style>
</head>
<body>
  <div class="card">
    <h1>&gt;_ PiG-DSH Web &amp; Piggy/mygo Bridge</h1>
    <p>Live JSON snapshot from <code>/api/dsh/state</code> (read-only <code>$DSH_HOME</code> + DSH v4 sessions + GoalBar):</p>
    <pre id="state">Loading…</pre>
  </div>
  <script>
    fetch('/api/dsh/state').then(r => r.json()).then(d => {
      document.getElementById('state').textContent = JSON.stringify(d, null, 2);
    }).catch(err => {
      document.getElementById('state').textContent = String(err);
    });
  </script>
</body>
</html>
`

func validateHost(host string) error {
	h := strings.TrimSpace(host)
	if h == "" || h == "0.0.0.0" || h == "::" || h == "*" {
		return fmt.Errorf("wildcard host %q is rejected (matching DSH web security policy); bind to 127.0.0.1 or localhost", host)
	}
	return nil
}

func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("pig-dsh-web", flag.ContinueOnError)
	fs.SetOutput(out)
	host := fs.String("host", "127.0.0.1", "Loopback host to bind (wildcards rejected)")
	port := fs.Int("port", 3080, "TCP port (0 for OS-assigned)")
	profile := fs.String("profile", "", "DSH profile name (default $DSH_PROFILE or web)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if err := validateHost(*host); err != nil {
		return err
	}

	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	addr := net.JoinHostPort(*host, fmt.Sprintf("%d", *port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Handler:           NewHandler(cwd, home, *profile),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		_, _ = fmt.Fprintf(out, "pig-dsh-web listening on http://%s\n", ln.Addr().String())
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return srv.Shutdown(shutCtx)
	case err := <-errCh:
		return err
	}
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "pig-dsh-web: %v\n", err)
		os.Exit(1)
	}
}
