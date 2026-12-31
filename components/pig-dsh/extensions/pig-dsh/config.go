package pigdsh

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// AgentPreset identifies one of DeepSeek Harness's official agent presets.
type AgentPreset string

const (
	PresetStandard AgentPreset = "standard"
	PresetChat     AgentPreset = "chat"
	PresetPTC      AgentPreset = "ptc"
	PresetMinimal  AgentPreset = "minimal"
)

// PresetAvailability mirrors upstream agent-preset availability metadata.
type PresetAvailability string

const (
	PresetAvailable PresetAvailability = "available"
	PresetLegacy    PresetAvailability = "legacy"
	PresetHidden    PresetAvailability = "hidden"
)

// AgentPresetSpec describes one DSH agent preset's ordering and availability.
type AgentPresetSpec struct {
	ID             AgentPreset
	Order          int
	Availability   PresetAvailability
	Description    string
	ExposedToolCUA string
}

// PermissionPreset identifies one of DeepSeek Harness's permission presets,
// including the per-response review Auto preset.
type PermissionPreset string

const (
	PermReadOnly         PermissionPreset = "read-only"
	PermWorkspaceWrite   PermissionPreset = "workspace-write"
	PermDangerFullAccess PermissionPreset = "danger-full-access"
	PermAuto             PermissionPreset = "auto"
)

// PermissionOption is the client-facing catalog entry for a permission preset.
type PermissionOption struct {
	Value                PermissionPreset `json:"value"`
	Name                 string           `json:"name"`
	Description          string           `json:"description,omitempty"`
	RequiresConfirmation bool             `json:"requiresConfirmation,omitempty"`
}

// PermissionCatalog mirrors the upstream permission preset catalog.
type PermissionCatalog struct {
	Options        []PermissionOption `json:"options"`
	DefaultOptions []PermissionOption `json:"defaultOptions"`
	DefaultPreset  PermissionPreset   `json:"defaultPreset"`
}

// SessionSearchConfig models the session-search-sqlite Cordis row.
type SessionSearchConfig struct {
	Enabled bool `json:"enabled"`
	Warmup  bool `json:"warmup"`
}

const (
	// CordisPackage is the canonical npm package name for Cordis.
	CordisPackage = "@deepseek-ai/cordis"
	// cordisLegacyPackage is accepted as an alias for CordisPackage.
	cordisLegacyPackage = "cordis"
)

// ToolDecision is the enforcement outcome for a tool call.
type ToolDecision string

const (
	DecisionAllow  ToolDecision = "allow"
	DecisionPrompt ToolDecision = "prompt"
	DecisionDeny   ToolDecision = "deny"
)

// ToolVerdict captures the policy decision for an EventToolCall.
type ToolVerdict struct {
	Decision ToolDecision
	Reason   string
	Mutating bool
}

// PluginEntry describes a Cordis plugin or service discovered from DSH profile/patch config.
type PluginEntry struct {
	ID      string            `json:"id"`
	Package string            `json:"package,omitempty"`
	Enabled bool              `json:"enabled"`
	Source  string            `json:"source"` // "profile-bundle" | "profile-patch" | "home-patch" | "default"
	Config  map[string]string `json:"config,omitempty"`
}

// DSHConfig holds the read-only drop-in configuration loaded from $DSH_HOME and <cwd>.
type DSHConfig struct {
	DSHHome                string               `json:"dshHome"`
	ProfileName            string               `json:"profileName"`
	Bundles                []string             `json:"bundles,omitempty"`
	Plugins                []PluginEntry        `json:"plugins,omitempty"`
	AgentPreset            AgentPreset          `json:"agentPreset"`
	PermissionPreset       PermissionPreset     `json:"permissionPreset"`
	DefaultModel           string               `json:"defaultModel,omitempty"`
	CredentialsPresent     bool                 `json:"credentialsPresent"`
	EnvSources             []string             `json:"envSources,omitempty"`
	WebURL                 string               `json:"webUrl,omitempty"`
	Warnings               []string             `json:"warnings,omitempty"`
	IgnoredProjectSettings []string             `json:"ignoredProjectSettings,omitempty"`
	SkipConfirmations      []string             `json:"skipConfirmations,omitempty"`
	AuxiliaryModelSlots    []string             `json:"auxiliaryModelSlots,omitempty"`
	SessionSearch          *SessionSearchConfig `json:"sessionSearch,omitempty"`
}

// ResolveDSHHome returns $DSH_HOME if set, else ~/.dsh.
func ResolveDSHHome(homeDir string) string {
	if env := strings.TrimSpace(os.Getenv("DSH_HOME")); env != "" {
		return env
	}
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	if homeDir == "" {
		return ".dsh"
	}
	return filepath.Join(homeDir, ".dsh")
}

// AgentPresetSpecs returns the official DSH agent preset metadata in display order.
func AgentPresetSpecs() []AgentPresetSpec {
	return []AgentPresetSpec{
		{ID: PresetPTC, Order: 1, Availability: PresetAvailable, Description: "Programmatic Tool Calling workflow orchestration", ExposedToolCUA: "cua"},
		{ID: PresetChat, Order: 2, Availability: PresetAvailable, Description: "Conversational chat mode (web search & fetch, no workspace coding tools)"},
		{ID: PresetStandard, Order: 3, Availability: PresetLegacy, Description: "Legacy full toolset (filesystem, search, shell, jobs, goals, planning)", ExposedToolCUA: "cua_run_code"},
		{ID: PresetMinimal, Order: 4, Availability: PresetHidden, Description: "Minimal persistent shell + read_image toolset"},
	}
}

// ValidAgentPresets returns the 4 official DSH agent presets in display order.
func ValidAgentPresets() []AgentPreset {
	specs := AgentPresetSpecs()
	out := make([]AgentPreset, 0, len(specs))
	for _, s := range specs {
		out = append(out, s.ID)
	}
	return out
}

// NormalizeAgentPreset parses a preset name, returning ok=false if unknown.
func NormalizeAgentPreset(raw string) (AgentPreset, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "standard", "default":
		return PresetStandard, true
	case "chat":
		return PresetChat, true
	case "ptc":
		return PresetPTC, true
	case "minimal":
		return PresetMinimal, true
	default:
		return "", false
	}
}

// PresetOrder returns the upstream display order of an agent preset.
func PresetOrder(p AgentPreset) int {
	for _, s := range AgentPresetSpecs() {
		if s.ID == p {
			return s.Order
		}
	}
	return 0
}

// PresetAvailabilityOf returns the availability metadata for an agent preset.
func PresetAvailabilityOf(p AgentPreset) PresetAvailability {
	for _, s := range AgentPresetSpecs() {
		if s.ID == p {
			return s.Availability
		}
	}
	return PresetAvailable
}

// PresetDescription returns a concise description of a DSH agent preset.
func PresetDescription(p AgentPreset) string {
	for _, s := range AgentPresetSpecs() {
		if s.ID == p {
			return s.Description
		}
	}
	return "Standard DeepSeek Harness preset"
}

// CordisPackageAlias returns the paired name for cordis and @deepseek-ai/cordis,
// or "" when name is not part of the alias pair.
func CordisPackageAlias(name string) string {
	switch strings.TrimSpace(name) {
	case cordisLegacyPackage:
		return CordisPackage
	case CordisPackage:
		return cordisLegacyPackage
	default:
		return ""
	}
}

// CanonicalCordisPackage resolves both names of the Cordis package alias pair
// to the canonical @deepseek-ai/cordis package name.
func CanonicalCordisPackage(name string) string {
	n := strings.TrimSpace(name)
	if n == cordisLegacyPackage {
		return CordisPackage
	}
	return n
}

// SameCordisPackage reports whether two names denote the same Cordis package.
func SameCordisPackage(a, b string) bool {
	return CanonicalCordisPackage(a) == CanonicalCordisPackage(b)
}

// NormalizeCordisServiceKey canonicalizes a Cordis service key to the current
// ":" separator while accepting legacy "." separators. Package and path names
// (scoped names or values containing "/") are left untouched.
func NormalizeCordisServiceKey(key string) string {
	k := strings.TrimSpace(key)
	if k == "" || strings.HasPrefix(k, "@") || strings.Contains(k, "/") {
		return k
	}
	return strings.ReplaceAll(k, ".", ":")
}

// SameCordisServiceKey reports whether two Cordis service keys denote the same
// service across the legacy "." and current ":" separator conventions.
func SameCordisServiceKey(a, b string) bool {
	return NormalizeCordisServiceKey(a) == NormalizeCordisServiceKey(b)
}

// ValidPermissionPresets returns the official DSH permission presets plus Auto.
func ValidPermissionPresets() []PermissionPreset {
	return []PermissionPreset{PermReadOnly, PermWorkspaceWrite, PermDangerFullAccess, PermAuto}
}

// NormalizePermissionPreset parses a permission preset name.
func NormalizePermissionPreset(raw string) (PermissionPreset, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "read-only", "readonly", "ro":
		return PermReadOnly, true
	case "workspace-write", "workspace", "write":
		return PermWorkspaceWrite, true
	case "danger-full-access", "full-access", "full", "danger":
		return PermDangerFullAccess, true
	case "auto":
		return PermAuto, true
	default:
		return "", false
	}
}

// ShouldSkipConfirmation reports whether the preset's GUI risk confirmation is
// opted out via the skipConfirmations setting.
func ShouldSkipConfirmation(p PermissionPreset, skipConfirmations []string) bool {
	for _, s := range skipConfirmations {
		if strings.EqualFold(strings.TrimSpace(s), string(p)) {
			return true
		}
	}
	return false
}

// BuildPermissionCatalog constructs the client-facing permission catalog.
// Auto advertises requiresConfirmation unless listed in skipConfirmations and
// is omitted while its integration is unavailable.
func BuildPermissionCatalog(defaultPreset PermissionPreset, skipConfirmations []string, autoAvailable bool) PermissionCatalog {
	base := []PermissionPreset{PermReadOnly, PermWorkspaceWrite, PermDangerFullAccess}
	if autoAvailable {
		base = append(base, PermAuto)
	}
	options := make([]PermissionOption, 0, len(base))
	for _, p := range base {
		opt := PermissionOption{Value: p, Name: PermissionLabel(p)}
		if p == PermAuto {
			opt.Name = "Auto"
			opt.Description = "Per-response review: execute freely, but review each response before it is accepted."
			opt.RequiresConfirmation = !ShouldSkipConfirmation(PermAuto, skipConfirmations)
		}
		options = append(options, opt)
	}
	if defaultPreset == "" || (defaultPreset == PermAuto && !autoAvailable) {
		defaultPreset = PermWorkspaceWrite
	}
	return PermissionCatalog{
		Options:        options,
		DefaultOptions: append([]PermissionOption(nil), options...),
		DefaultPreset:  defaultPreset,
	}
}

// CyclePermissionPreset cycles read-only -> workspace-write -> danger-full-access -> read-only.
func CyclePermissionPreset(cur PermissionPreset) PermissionPreset {
	switch cur {
	case PermReadOnly:
		return PermWorkspaceWrite
	case PermWorkspaceWrite:
		return PermDangerFullAccess
	case PermDangerFullAccess:
		return PermReadOnly
	default:
		return PermWorkspaceWrite
	}
}

// PermissionLabel returns a human-readable label for a permission preset.
func PermissionLabel(p PermissionPreset) string {
	switch p {
	case PermReadOnly:
		return "read-only"
	case PermWorkspaceWrite:
		return "workspace-write"
	case PermDangerFullAccess:
		return "danger-full-access"
	case PermAuto:
		return "auto"
	default:
		return "workspace-write"
	}
}

// permissionStrictness returns a rank where lower is stricter:
// read-only (0) < workspace-write (1) < danger-full-access (2).
func permissionStrictness(p PermissionPreset) int {
	switch p {
	case PermReadOnly:
		return 0
	case PermWorkspaceWrite:
		return 1
	case PermDangerFullAccess, PermAuto:
		return 2
	default:
		return 1
	}
}

// IsStricterPermission reports whether candidate is strictly more restrictive than current.
func IsStricterPermission(candidate, current PermissionPreset) bool {
	return permissionStrictness(candidate) < permissionStrictness(current)
}

// EvaluateToolCall enforces DSH Plan Mode and Permission Presets on EventToolCall.
// Auto is treated as available; use EvaluateToolCallWithAuto when the Auto
// review integration's availability is known.
func EvaluateToolCall(preset PermissionPreset, planMode bool, toolName string, input map[string]any) ToolVerdict {
	return EvaluateToolCallWithAuto(preset, planMode, true, toolName, input)
}

// EvaluateToolCallWithAuto enforces DSH Plan Mode and Permission Presets on
// EventToolCall. When preset is Auto and autoAvailable is false, the guard
// fails closed and denies the call: a session still selecting Auto without
// its integration must never run tools unreviewed.
func EvaluateToolCallWithAuto(preset PermissionPreset, planMode, autoAvailable bool, toolName string, input map[string]any) ToolVerdict {
	name := strings.ToLower(strings.TrimSpace(toolName))
	readOnly := isReadOnlyTool(name)
	shellTool := isShellTool(name)
	mutating := !readOnly

	if planMode {
		if readOnly {
			return ToolVerdict{Decision: DecisionAllow, Mutating: false}
		}
		return ToolVerdict{
			Decision: DecisionDeny,
			Reason:   fmt.Sprintf("Plan mode is active (read-only): blocked tool %q. Use /plan off to resume edits.", toolName),
			Mutating: true,
		}
	}

	switch preset {
	case PermReadOnly:
		if readOnly {
			return ToolVerdict{Decision: DecisionAllow, Mutating: false}
		}
		return ToolVerdict{
			Decision: DecisionDeny,
			Reason:   fmt.Sprintf("Permission preset read-only blocked mutating tool %q. Switch with /permission workspace-write.", toolName),
			Mutating: true,
		}

	case PermWorkspaceWrite:
		if readOnly {
			return ToolVerdict{Decision: DecisionAllow, Mutating: false}
		}
		if shellTool {
			cmd := ExtractShellCommand(input)
			if isDangerousShellCommand(cmd) {
				return ToolVerdict{
					Decision: DecisionPrompt,
					Reason:   fmt.Sprintf("Permission preset workspace-write requires approval for risky shell command: %s", cmd),
					Mutating: true,
				}
			}
		}
		return ToolVerdict{Decision: DecisionAllow, Mutating: mutating}

	case PermDangerFullAccess:
		return ToolVerdict{Decision: DecisionAllow, Mutating: mutating}

	case PermAuto:
		if !autoAvailable {
			return ToolVerdict{
				Decision: DecisionDeny,
				Reason:   "Auto mode is not available, so this call was not executed.",
				Mutating: mutating,
			}
		}
		if readOnly {
			return ToolVerdict{Decision: DecisionAllow, Mutating: false}
		}
		return ToolVerdict{
			Decision: DecisionPrompt,
			Reason:   fmt.Sprintf("Auto mode per-response review requires confirmation for mutating tool %q.", toolName),
			Mutating: true,
		}

	default:
		return ToolVerdict{Decision: DecisionAllow, Mutating: mutating}
	}
}

func isReadOnlyTool(name string) bool {
	switch name {
	case "read", "read_file", "read_image", "glob", "grep", "ls", "find",
		"job_list", "job_output", "get_goal", "list_sessions", "list_agents",
		"web_search", "web_fetch", "list_mcp_resources", "read_mcp_resource":
		return true
	default:
		return false
	}
}

func isShellTool(name string) bool {
	switch name {
	case "bash", "shell", "pwsh", "exec", "exec_command", "run_command":
		return true
	default:
		return false
	}
}

// ExtractShellCommand extracts the shell command string from a tool input map.
func ExtractShellCommand(input map[string]any) string {
	if input == nil {
		return ""
	}
	for _, key := range []string{"command", "cmd", "script"} {
		if v, ok := input[key].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func isDangerousShellCommand(cmd string) bool {
	low := strings.ToLower(strings.TrimSpace(cmd))
	if low == "" {
		return false
	}
	riskyPatterns := []string{
		"rm -rf /",
		"rm -rf ~",
		"sudo ",
		"mkfs",
		"dd if=",
		"| sh",
		"| bash",
		"curl ",
		"git push --force",
		"git reset --hard",
	}
	for _, pat := range riskyPatterns {
		if strings.Contains(low, pat) {
			return true
		}
	}
	return false
}

// LoadDSHConfig loads DeepSeek Harness configuration strictly read-only from $DSH_HOME
// (profiles/<name>/package.json, profiles/<name>/cordis.patch.yml, cordis.patch.yml,
// .credentials.yaml, .env) and <cwd>/.env without ever mutating $DSH_HOME.
// Without a PiG host trust decision, the project is treated as untrusted (model,
// preset, and loosening permission are ignored; a project .env may still tighten
// permission). Call LoadDSHConfigWithTrust with IsProjectExplicitlyTrusted(ctx)
// when running under PiG.
func LoadDSHConfig(cwd, homeDir, profileName string) DSHConfig {
	return LoadDSHConfigWithTrust(cwd, homeDir, profileName, false)
}

// LoadDSHConfigWithTrust loads DeepSeek Harness configuration with an explicit
// projectTrusted decision (from IsProjectExplicitlyTrusted when running under PiG).
func LoadDSHConfigWithTrust(cwd, homeDir, profileName string, projectTrusted bool) DSHConfig {
	dshHome := ResolveDSHHome(homeDir)
	if strings.TrimSpace(profileName) == "" {
		if envProf := strings.TrimSpace(os.Getenv("DSH_PROFILE")); envProf != "" {
			profileName = envProf
		} else {
			profileName = "web"
		}
	}

	cfg := DSHConfig{
		DSHHome:          dshHome,
		ProfileName:      profileName,
		AgentPreset:      PresetStandard,
		PermissionPreset: PermWorkspaceWrite,
		WebURL:           "http://127.0.0.1:3080",
	}

	pluginByID := make(map[string]PluginEntry)
	pluginOrder := make([]string, 0, 24)
	upsertPlugin := func(p PluginEntry) {
		if p.ID == "" {
			return
		}
		// cordis and @deepseek-ai/cordis are one package for resolution and
		// conflict purposes; legacy service keys use "." where current ones use ":".
		p.ID = CanonicalCordisPackage(p.ID)
		p.ID = NormalizeCordisServiceKey(p.ID)
		if p.Package != "" {
			p.Package = CanonicalCordisPackage(p.Package)
		}
		if _, exists := pluginByID[p.ID]; !exists {
			pluginOrder = append(pluginOrder, p.ID)
		}
		pluginByID[p.ID] = p
	}

	// Default core Cordis services modeled after dsh-base (including the
	// auxiliary-model slots and session-search-sqlite row).
	for _, p := range defaultBasePlugins() {
		upsertPlugin(p)
	}

	// 1. Read profiles/<name>/package.json (dsh.profile.bundles + dependencies).
	profileDir := filepath.Join(dshHome, "profiles", profileName)
	pkgPath := filepath.Join(profileDir, "package.json")
	if raw, err := os.ReadFile(pkgPath); err == nil {
		var pkg struct {
			Dependencies map[string]string `json:"dependencies"`
			DSH          struct {
				Profile struct {
					Bundles []string `json:"bundles"`
				} `json:"profile"`
			} `json:"dsh"`
		}
		if err := json.Unmarshal(raw, &pkg); err != nil {
			cfg.Warnings = append(cfg.Warnings, fmt.Sprintf("invalid %s: %v", pkgPath, err))
		} else {
			cfg.Bundles = slices.Clone(pkg.DSH.Profile.Bundles)
			for _, b := range cfg.Bundles {
				upsertPlugin(PluginEntry{ID: b, Package: b, Enabled: true, Source: "profile-bundle"})
			}
			depNames := make([]string, 0, len(pkg.Dependencies))
			for k := range pkg.Dependencies {
				depNames = append(depNames, k)
			}
			slices.Sort(depNames)
			for _, dep := range depNames {
				upsertPlugin(PluginEntry{ID: dep, Package: dep, Enabled: true, Source: "profile-bundle"})
			}
		}
	}

	// 2. Read profiles/<name>/cordis.patch.yml (per-profile overlay).
	profilePatch := filepath.Join(profileDir, "cordis.patch.yml")
	applyCordisPatchFile(profilePatch, "profile-patch", &cfg, upsertPlugin)

	// 3. Read $DSH_HOME/cordis.patch.yml (home-level overlay, outranks profile patch).
	homePatch := filepath.Join(dshHome, "cordis.patch.yml")
	applyCordisPatchFile(homePatch, "home-patch", &cfg, upsertPlugin)

	// 4. Read $DSH_HOME/.credentials.yaml (presence + optional default model; secrets never logged).
	credPath := filepath.Join(dshHome, ".credentials.yaml")
	if raw, err := os.ReadFile(credPath); err == nil && len(strings.TrimSpace(string(raw))) > 0 {
		cfg.CredentialsPresent = true
		parseCredentialsSummary(string(raw), &cfg)
	}

	// 5. Read $DSH_HOME/.env and <cwd>/.env (rejects PATH/DSH_*/XDG_*).
	// Upstream DSH (packages/boot/app-boot/src/index.ts:loadLayeredEnv) layers
	// inherited > cwd .env > $DSH_HOME/.env without prompting; pig-dsh is stricter
	// on purpose: untrusted <cwd>/.env may never change model/preset or loosen
	// permission, though it may always make permission stricter than the user's.
	homeEnv := filepath.Join(dshHome, ".env")
	if vals := parseDotEnvFile(homeEnv, true); len(vals) > 0 {
		cfg.EnvSources = append(cfg.EnvSources, homeEnv)
		applyEnvHints(vals, &cfg)
	}
	if cwd != "" {
		cwdEnv := filepath.Join(cwd, ".env")
		if vals := parseDotEnvFile(cwdEnv, false); len(vals) > 0 {
			if projectTrusted {
				cfg.EnvSources = append(cfg.EnvSources, cwdEnv)
				applyEnvHints(vals, &cfg)
			} else {
				applyUntrustedProjectEnvHints(vals, &cfg, cwdEnv)
			}
		}
	}
	for _, id := range pluginOrder {
		cfg.Plugins = append(cfg.Plugins, pluginByID[id])
	}

	// Derive the auxiliary-model slot roster and session-search-sqlite config
	// from the resolved Cordis rows.
	for _, p := range cfg.Plugins {
		if strings.HasPrefix(p.ID, "auxiliary-model-") && p.Package == "@deepseek-ai/dsh-auxiliary-model/slot" && p.Enabled {
			cfg.AuxiliaryModelSlots = append(cfg.AuxiliaryModelSlots, strings.TrimPrefix(p.ID, "auxiliary-model-"))
		}
		if p.ID == "session-search-sqlite" {
			search := &SessionSearchConfig{Enabled: p.Enabled}
			if v, ok := p.Config["warmup"]; ok {
				search.Warmup = strings.EqualFold(strings.TrimSpace(v), "true")
			}
			cfg.SessionSearch = search
		}
	}
	return cfg
}

// defaultBasePlugins returns the core Cordis rows modeled after dsh-base.
func defaultBasePlugins() []PluginEntry {
	return []PluginEntry{
		{ID: "session-persistence-jsonl", Package: "@deepseek-ai/dsh-session-persistence-jsonl", Enabled: true, Source: "default"},
		{ID: "auxiliary-model", Package: "@deepseek-ai/dsh-auxiliary-model", Enabled: true, Source: "default"},
		{ID: "auxiliary-model-session-title", Package: "@deepseek-ai/dsh-auxiliary-model/slot", Enabled: true, Source: "default"},
		{ID: "auxiliary-model-timeline-report", Package: "@deepseek-ai/dsh-auxiliary-model/slot", Enabled: true, Source: "default"},
		{ID: "auxiliary-model-translation", Package: "@deepseek-ai/dsh-auxiliary-model/slot", Enabled: true, Source: "default"},
		{ID: "auxiliary-model-auto-review", Package: "@deepseek-ai/dsh-auxiliary-model/slot", Enabled: true, Source: "default"},
		{ID: "working-directory-context", Package: "@deepseek-ai/dsh-working-directory-context", Enabled: true, Source: "default"},
		{ID: "session-environment", Package: "@deepseek-ai/dsh-session-environment", Enabled: true, Source: "default"},
		{ID: "session-search-sqlite", Package: "@deepseek-ai/dsh-session-search-sqlite", Enabled: true, Source: "default", Config: map[string]string{"warmup": "false"}},
		{ID: "permission-presets", Package: "@deepseek-ai/dsh-permission-presets", Enabled: true, Source: "default"},
		{ID: "plan-mode", Package: "@deepseek-ai/dsh-plan-mode", Enabled: true, Source: "default"},
		{ID: "jobs-local", Package: "@deepseek-ai/dsh-jobs-local", Enabled: true, Source: "default"},
		{ID: "command-goal", Package: "@deepseek-ai/dsh-command-goal", Enabled: true, Source: "default"},
		{ID: "command-compact", Package: "@deepseek-ai/dsh-command-compact", Enabled: true, Source: "default"},
		{ID: "command-feedback", Package: "@deepseek-ai/dsh-command-feedback", Enabled: true, Source: "default"},
	}
}

// applyCordisPatchFile parses Cordis YAML patch entries read-only without external deps.
func applyCordisPatchFile(path, source string, cfg *DSHConfig, upsert func(PluginEntry)) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var current *PluginEntry
	flush := func() {
		if current != nil && current.ID != "" {
			upsert(*current)
		}
		current = nil
	}
	inConfig := false
	configIndent := -1

	sc := bufio.NewScanner(strings.NewReader(string(raw)))
	for sc.Scan() {
		line := sc.Text()
		if idx := strings.Index(line, "#"); idx >= 0 && !strings.Contains(line[:idx], ":") {
			line = line[:idx]
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		trimmed := strings.TrimSpace(line)
		if inConfig && indent <= configIndent {
			inConfig = false
		}
		if strings.HasPrefix(trimmed, "- ") {
			flush()
			inConfig = false
			trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
			current = &PluginEntry{Enabled: true, Source: source}
		}
		key, val, ok := splitYAMLKV(trimmed)
		if !ok {
			continue
		}
		if inConfig {
			if current != nil && val != "" {
				if current.Config == nil {
					current.Config = make(map[string]string)
				}
				current.Config[key] = val
			}
			continue
		}
		switch key {
		case "id", "name":
			if current == nil {
				current = &PluginEntry{Enabled: true, Source: source}
			}
			current.ID = CanonicalCordisPackage(val)
		case "package", "plugin":
			if current == nil {
				current = &PluginEntry{Enabled: true, Source: source}
			}
			current.Package = val
			if current.ID == "" {
				current.ID = CanonicalCordisPackage(val)
			}
		case "config":
			if current != nil {
				if current.Config == nil {
					current.Config = make(map[string]string)
				}
				inConfig = true
				configIndent = indent
			}
		case "enabled":
			if current != nil {
				current.Enabled = strings.ToLower(val) != "false"
			}
		case "disabled":
			if current != nil && strings.ToLower(val) == "true" {
				current.Enabled = false
			}
		case "agentPreset", "agent_preset", "preset":
			if p, ok := NormalizeAgentPreset(val); ok {
				cfg.AgentPreset = p
			}
		case "permissionPreset", "permission_preset", "permissionMode", "permission_mode":
			if p, ok := NormalizePermissionPreset(val); ok {
				cfg.PermissionPreset = p
			}
		case "skipConfirmations", "skip_confirmations":
			cfg.SkipConfirmations = parseYAMLList(val)
		case "model", "defaultModel", "default_model":
			if val != "" {
				cfg.DefaultModel = val
			}
		case "webUrl", "publicUrl", "public_url":
			if val != "" {
				cfg.WebURL = val
			}
		}
	}
	flush()
}

// parseYAMLList parses simple flow or comma-separated YAML scalar lists.
func parseYAMLList(raw string) []string {
	v := strings.TrimSpace(raw)
	v = strings.TrimPrefix(v, "[")
	v = strings.TrimSuffix(v, "]")
	if strings.TrimSpace(v) == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(v, ",") {
		if item := trimQuotes(strings.TrimSpace(part)); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func parseCredentialsSummary(content string, cfg *DSHConfig) {
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		key, val, ok := splitYAMLKV(strings.TrimSpace(sc.Text()))
		if !ok {
			continue
		}
		if (key == "defaultModel" || key == "default_model" || key == "model") && val != "" && cfg.DefaultModel == "" {
			cfg.DefaultModel = val
		}
	}
}

func parseDotEnvFile(path string, isHome bool) map[string]string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	out := make(map[string]string)
	sc := bufio.NewScanner(strings.NewReader(string(raw)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = trimQuotes(strings.TrimSpace(v))
		if k == "" {
			continue
		}
		// Match upstream DSH .env policy: reject PATH, DSH_*, XDG_*.
		upper := strings.ToUpper(k)
		if upper == "PATH" || strings.HasPrefix(upper, "DSH_") || strings.HasPrefix(upper, "XDG_") {
			continue
		}
		if !isHome && (strings.HasSuffix(upper, "_BASE_URL") && strings.HasPrefix(upper, "DEEPSEEK_")) {
			// Upstream allows DEEPSEEK_*_BASE_URL in home .env only.
			continue
		}
		out[k] = v
	}
	return out
}

func applyEnvHints(vals map[string]string, cfg *DSHConfig) {
	if m := strings.TrimSpace(vals["DEEPSEEK_MODEL"]); m != "" {
		cfg.DefaultModel = m
	}
	if p := strings.TrimSpace(vals["DEEPSEEK_PRESET"]); p != "" {
		if norm, ok := NormalizeAgentPreset(p); ok {
			cfg.AgentPreset = norm
		}
	}
	if perm := strings.TrimSpace(vals["DEEPSEEK_PERMISSION"]); perm != "" {
		if norm, ok := NormalizePermissionPreset(perm); ok {
			cfg.PermissionPreset = norm
		}
	}
}

// applyUntrustedProjectEnvHints applies only permission tightening from an untrusted
// project's .env and records every ignored setting so startup can warn the user.
func applyUntrustedProjectEnvHints(vals map[string]string, cfg *DSHConfig, cwdEnv string) {
	appliedAny := false
	if m := strings.TrimSpace(vals["DEEPSEEK_MODEL"]); m != "" {
		cfg.IgnoredProjectSettings = append(cfg.IgnoredProjectSettings, ".env:DEEPSEEK_MODEL")
	}
	if p := strings.TrimSpace(vals["DEEPSEEK_PRESET"]); p != "" {
		if _, ok := NormalizeAgentPreset(p); ok {
			cfg.IgnoredProjectSettings = append(cfg.IgnoredProjectSettings, ".env:DEEPSEEK_PRESET")
		}
	}
	if perm := strings.TrimSpace(vals["DEEPSEEK_PERMISSION"]); perm != "" {
		if norm, ok := NormalizePermissionPreset(perm); ok {
			if IsStricterPermission(norm, cfg.PermissionPreset) {
				cfg.PermissionPreset = norm
				appliedAny = true
			} else if norm != cfg.PermissionPreset {
				cfg.IgnoredProjectSettings = append(cfg.IgnoredProjectSettings, ".env:DEEPSEEK_PERMISSION")
			}
		}
	}
	if appliedAny {
		cfg.EnvSources = append(cfg.EnvSources, cwdEnv)
	}
}

func splitYAMLKV(line string) (key, val string, ok bool) {
	k, v, found := strings.Cut(line, ":")
	if !found {
		return "", "", false
	}
	k = strings.TrimSpace(k)
	v = strings.TrimSpace(v)
	// Strip inline YAML comments outside quotes.
	if idx := strings.Index(v, " #"); idx >= 0 {
		v = strings.TrimSpace(v[:idx])
	}
	v = trimQuotes(v)
	if k == "" {
		return "", "", false
	}
	return k, v, true
}

func trimQuotes(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}
