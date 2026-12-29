package main

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The OS query can involve IPC. Share one check across the sheet, player
// and lyrics, off the paint thread and only while a cover is mounted.
func (b *backdropState) watchPower(c *ui.Context) *ui.Signal[bool] {
	if b.power == nil {
		b.power = ui.NewSignal(mygo.App.IsReady())
	}
	if !mygo.App.IsReady() {
		return b.power
	}
	b.users++
	if b.users == 1 {
		var check func()
		check = func() {
			if c.WindowHidden().Peek() {
				b.cancel = c.After(2*time.Second, check)
				return
			}
			cancelled := false
			b.cancel = func() { cancelled = true }
			go func() {
				low := systemPowerSaver()
				c.Post(func() {
					if cancelled {
						return
					}
					b.power.Set(low)
					b.cancel = c.After(2*time.Second, check)
				})
			}()
		}
		check()
	}
	ui.OnCleanup(func() {
		b.users--
		if b.users == 0 {
			b.cancel()
			b.cancel = nil
		}
	})
	return b.power
}
