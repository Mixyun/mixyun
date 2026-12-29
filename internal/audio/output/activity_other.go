//go:build ios || android || !(windows || linux || darwin) || !(amd64 || arm64)

package output

import "context"

// On phones the native media session delivers interruptions directly.
func (ActivityMonitor) watchActivity(context.Context, func(bool, bool)) {}
