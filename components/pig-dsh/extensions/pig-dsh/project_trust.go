package pigdsh

import "github.com/MichaelKinsy/PiG/extensions/sdk"

// IsProjectExplicitlyTrusted reports whether the host's three-state project
// trust decision is explicitly trusted (`sdk.ProjectTrustStateTrusted`).
//
// `sdk.ProjectTrustStateRefused`, `sdk.ProjectTrustStateUndecided`, any
// unknown value, or any error (including an older host that does not implement
// `projectTrustState`) is treated as not trusted.
func IsProjectExplicitlyTrusted(ctx sdk.Context) bool {
	state, err := ctx.ProjectTrustState()
	if err != nil {
		return false
	}
	return state == sdk.ProjectTrustStateTrusted
}
