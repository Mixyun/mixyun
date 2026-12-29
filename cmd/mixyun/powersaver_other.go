//go:build android || ios || (!linux && !darwin && !windows)

package main

import "github.com/egoist/mygo"

func systemPowerSaver() bool { return mygo.Power.Battery().LowPower }
