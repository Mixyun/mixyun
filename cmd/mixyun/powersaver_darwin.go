//go:build darwin && !ios

package main

import (
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

func systemPowerSaver() bool {
	var low bool
	mygo.RunOnMain(func() {
		withPool(func() {
			info := class("NSProcessInfo").Send(sel("processInfo"))
			mode := sel("isLowPowerModeEnabled")
			low = objc.Send[bool](info, sel("respondsToSelector:"), mode) && objc.Send[bool](info, mode)
		})
	})
	return low
}
