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
