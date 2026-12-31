package pigdsh

import "github.com/Pi-in-Go/PiG/extensions/sdk"

// IsProjectExplicitlyTrusted reports whether the host reports the current
// project as trusted (`ctx.IsProjectTrusted()`).
//
// False or any error (including an older host that does not implement
// `isProjectTrusted`) is treated as not trusted.
func IsProjectExplicitlyTrusted(ctx sdk.Context) bool {
	trusted, err := ctx.IsProjectTrusted()
	if err != nil {
		return false
	}
	return trusted
}
