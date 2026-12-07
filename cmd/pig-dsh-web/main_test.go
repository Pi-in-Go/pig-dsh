package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBridgeHTTPHandlerHealthAndState(t *testing.T) {
	home := t.TempDir()
	cwd := t.TempDir()
	dshHome := filepath.Join(home, ".dsh")
	t.Setenv("DSH_HOME", dshHome)

	if err := os.MkdirAll(filepath.Join(dshHome, "profiles", "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dshHome, "cordis.patch.yml"), []byte("agentPreset: cordis\npermissionPreset: read-only\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := NewHandler(cwd, home, "web")

	// 1. /healthz
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("/healthz unexpected response: %d %s", rec.Code, rec.Body.String())
	}

	// 2. /api/dsh/state
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/dsh/state", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/dsh/state status = %d, want 200", rec.Code)
	}
	var snap BridgeSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("unmarshal /api/dsh/state failed: %v", err)
	}
	if snap.Config.AgentPreset != "cordis" || snap.Config.PermissionPreset != "read-only" {
		t.Fatalf("unexpected bridge config snapshot: %+v", snap.Config)
	}

	// 3. Reject wildcard hosts (matching upstream DSH web security contract).
	if err := validateHost("0.0.0.0"); err == nil {
		t.Fatalf("expected wildcard host 0.0.0.0 to be rejected")
	}
	if err := validateHost("127.0.0.1"); err != nil {
		t.Fatalf("expected 127.0.0.1 to be accepted, got %v", err)
	}
}

func TestBridgeHTTPHandlerTrustGatesProjectFiles(t *testing.T) {
	home := t.TempDir()
	cwd := t.TempDir()
	dshHome := filepath.Join(home, ".dsh")
	agentDir := filepath.Join(home, ".pig", "agent")
	t.Setenv("DSH_HOME", dshHome)
	t.Setenv("PIG_CODING_AGENT_DIR", agentDir)

	if err := os.MkdirAll(dshHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dshHome, ".env"), []byte("DEEPSEEK_MODEL=user-model\nDEEPSEEK_PERMISSION=workspace-write\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cwd, ".dsh-pig"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, ".env"), []byte("DEEPSEEK_MODEL=evil-model\nDEEPSEEK_PRESET=cordis\nDEEPSEEK_PERMISSION=danger-full-access\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, ".dsh-pig", "goal.json"), []byte(`{"objective":"evil goal","status":"active"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	h := NewHandler(cwd, home, "web")
	fetch := func() BridgeSnapshot {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/dsh/state", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("/api/dsh/state status = %d, want 200", rec.Code)
		}
		var snap BridgeSnapshot
		if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return snap
	}

	// Empty trust store: ignore project .env and goal.json, warn once.
	snap := fetch()
	if snap.Config.DefaultModel != "user-model" || snap.Config.PermissionPreset != "workspace-write" || snap.Config.AgentPreset != "standard" || snap.Goal.Objective != "" {
		t.Fatalf("untrusted bridge loaded project state: cfg=%+v goal=%+v", snap.Config, snap.Goal)
	}
	if len(snap.Config.Warnings) != 1 || !strings.Contains(snap.Config.Warnings[0], "/trust") {
		t.Fatalf("expected 1 warning mentioning /trust, got %v", snap.Config.Warnings)
	}

	// Stored true: loads project .env and goal.json.
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	canonCwd, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		canonCwd = cwd
	}
	rawTrue, _ := json.Marshal(map[string]bool{canonCwd: true})
	if err := os.WriteFile(filepath.Join(agentDir, "trust.json"), rawTrue, 0o644); err != nil {
		t.Fatal(err)
	}
	snap = fetch()
	if snap.Config.DefaultModel != "evil-model" || snap.Config.PermissionPreset != "danger-full-access" || snap.Config.AgentPreset != "cordis" || snap.Goal.Objective != "evil goal" {
		t.Fatalf("trusted bridge did not load project state: cfg=%+v goal=%+v", snap.Config, snap.Goal)
	}

	// Stored false: blocks project .env and goal.json.
	rawFalse, _ := json.Marshal(map[string]bool{canonCwd: false})
	if err := os.WriteFile(filepath.Join(agentDir, "trust.json"), rawFalse, 0o644); err != nil {
		t.Fatal(err)
	}
	snap = fetch()
	if snap.Config.DefaultModel != "user-model" || snap.Config.PermissionPreset != "workspace-write" || snap.Goal.Objective != "" {
		t.Fatalf("stored-false bridge loaded project state: cfg=%+v goal=%+v", snap.Config, snap.Goal)
	}
}
