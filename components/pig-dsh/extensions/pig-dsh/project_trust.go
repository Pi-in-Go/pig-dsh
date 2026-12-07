package pigdsh

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// IsProjectExplicitlyTrusted reports whether cwd is explicitly trusted for
// loading project-level pig-dsh settings and state (<cwd>/.env, <cwd>/.dsh-pig/goal.json).
//
// PiG's host IsProjectTrusted() returns true for a project that has no PiG
// project config files and no stored trust decision (see PiG
// coding/cli/cli_runtime_build.go:205-211 and coding/cli/project_trust.go:44-50:
// `saved == nil || *saved`). Because pig-dsh also reads non-PiG project files
// (.env, .dsh-pig/goal.json), this helper requires BOTH:
//  1. The host context reports trusted == true (errors or false => untrusted), AND
//  2. Either an explicit stored `true` decision for cwd or its nearest ancestor
//     in <agentDir>/trust.json (matching PiG's ProjectTrustStore.GetEntry in
//     internal/codingagent/trust_manager.go:307-330), OR
//     `"defaultProjectTrust": "always"` in the user's <agentDir>/settings.json
//     when no stored decision exists.
//
// Agent dir is PIG_CODING_AGENT_DIR, else ~/.pig/agent (ResolvePigAgentDir).
// Users record a decision with PiG's /trust command
// (internal/codingagent/slash_session_handlers.go:255-285).
func IsProjectExplicitlyTrusted(ctx sdk.Context, cwd, homeDir string) bool {
	trusted, err := ctx.IsProjectTrusted()
	if err != nil || !trusted {
		return false
	}
	return IsProjectExplicitlyTrustedOnDisk(cwd, homeDir)
}

// IsProjectExplicitlyTrustedOnDisk checks <agentDir>/trust.json and
// <agentDir>/settings.json without an sdk.Context (used by IsProjectExplicitlyTrusted
// and by the standalone pig-dsh-web bridge which has no extension host).
func IsProjectExplicitlyTrustedOnDisk(cwd, homeDir string) bool {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return false
	}
	agentDir := ResolvePigAgentDir(homeDir)
	if agentDir == "" {
		return false
	}

	decision, found, err := lookupStoredTrustDecision(filepath.Join(agentDir, "trust.json"), cwd)
	if err != nil {
		return false
	}
	if found {
		return decision
	}
	return hasDefaultProjectTrustAlways(filepath.Join(agentDir, "settings.json"))
}

// lookupStoredTrustDecision mirrors PiG's ProjectTrustStore.GetEntry
// (internal/codingagent/trust_manager.go:307-330): walk from the canonicalized
// cwd up through ancestor directories and return the nearest non-null boolean
// decision.
func lookupStoredTrustDecision(trustPath, cwd string) (decision bool, found bool, err error) {
	raw, err := os.ReadFile(trustPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, false, nil
		}
		return false, false, err
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var data map[string]*bool
	if err := json.Unmarshal(raw, &data); err != nil {
		return false, false, err
	}
	if len(data) == 0 {
		return false, false, nil
	}

	normCwd := canonicalTrustPath(cwd)
	// Build a lookup keyed by canonical comparison key so case differences on
	// Windows or symlinked paths in trust.json match consistently.
	byKey := make(map[string]*bool, len(data))
	for k, v := range data {
		if v == nil {
			continue
		}
		byKey[trustComparisonKey(canonicalTrustPath(k))] = v
		// Also index the cleaned raw key in case the stored path does not exist on disk.
		byKey[trustComparisonKey(filepath.Clean(k))] = v
	}

	for current := normCwd; ; current = filepath.Dir(current) {
		if v, ok := byKey[trustComparisonKey(current)]; ok && v != nil {
			return *v, true, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return false, false, nil
		}
	}
}

func hasDefaultProjectTrustAlways(settingsPath string) bool {
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		return false
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var settings struct {
		DefaultProjectTrust string `json:"defaultProjectTrust"`
	}
	if err := json.Unmarshal(raw, &settings); err != nil {
		return false
	}
	return settings.DefaultProjectTrust == "always"
}

func canonicalTrustPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(abs)
}

func trustComparisonKey(p string) string {
	clean := filepath.Clean(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(clean)
	}
	return clean
}
