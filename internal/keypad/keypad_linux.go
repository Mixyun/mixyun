//go:build linux && !android && (amd64 || arm64)

package keypad

// GTK 4 hands a key press to the event controllers of the window before
// the widget with the focus, MyGo's surface: a key controller of the
// window at the capture phase, connected after MyGo's own, sees the press
// first and may take it. Only the window with the keyboard's focus gets
// keys. GObject and GTK are called with purego, as MyGo calls them.

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"
)

const (
	gdkKPAdd = 0xffab

	gtkPhaseCapture = 1

	gdkControlMask = 1 << 2
	// otherMods are Alt's mask and the Windows key's: Mod4 on X11, and
	// GDK's Super, Hyper and Meta.
	otherMods = 1<<3 | 1<<6 | 1<<26 | 1<<27 | 1<<28
)

var (
	gSignalConnectData                    func(instance uintptr, signal string, handler, data, destroy uintptr, flags int32) uint64
	gtkEventControllerKeyNew              func() uintptr
	gtkEventControllerSetPropagationPhase func(controller uintptr, phase int32)
	gtkWidgetAddController                func(widget, controller uintptr)

	loadGObject = sync.OnceValue(func() error {
		gobject, err := purego.Dlopen("libgobject-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return fmt.Errorf("keypad: GObject: %w", err)
		}
		purego.RegisterLibFunc(&gSignalConnectData, gobject, "g_signal_connect_data")
		gtk, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return fmt.Errorf("keypad: GTK: %w", err)
		}
		purego.RegisterLibFunc(&gtkEventControllerKeyNew, gtk, "gtk_event_controller_key_new")
		purego.RegisterLibFunc(&gtkEventControllerSetPropagationPhase, gtk, "gtk_event_controller_set_propagation_phase")
		purego.RegisterLibFunc(&gtkWidgetAddController, gtk, "gtk_widget_add_controller")
		return nil
	})
	// keyPress is keyPressed as a callback, which purego makes a limited
	// number of: once.
	keyPress = sync.OnceValue(func() uintptr { return purego.NewCallback(keyPressed) })

	// watchers are what runs at a press, by the number of their Watch,
	// which the handler is given: a window's address may come back.
	watchers  sync.Map
	lastWatch atomic.Uintptr
)

func watch(win uintptr, plus func() bool) (func(), error) {
	if win == 0 {
		return nil, errors.New("keypad: no such window")
	}
	if err := loadGObject(); err != nil {
		return nil, err
	}
	id := lastWatch.Add(1)
	controller := gtkEventControllerKeyNew()
	if controller == 0 {
		return nil, errors.New("keypad: no key controller")
	}
	gtkEventControllerSetPropagationPhase(controller, gtkPhaseCapture)
	if gSignalConnectData(controller, "key-pressed", keyPress(), id, 0, 0) == 0 {
		return nil, errors.New("keypad: no key-pressed on the controller")
	}
	watchers.Store(id, plus)
	gtkWidgetAddController(win, controller)
	// The controller stays, and passes every key on: the window may be
	// gone at stop, and its controllers with it.
	return func() { watchers.Delete(id) }, nil
}

// keyPressed is the key-pressed handler of the window's key controller, on
// GTK's thread.
func keyPressed(_ uintptr, keyval, _ uint32, state uint32, id uintptr) bool {
	if !plusPressed(keyval, state) {
		return false
	}
	plus, ok := watchers.Load(id)
	// Taken, the press goes no further: not to the surface, nor its input
	// method, which would type a "+".
	return ok && plus.(func() bool)()
}

// plusPressed tells whether keyval is the keypad's + with Ctrl held,
// without Alt or the Windows key: held as it repeats too.
func plusPressed(keyval, state uint32) bool {
	return keyval == gdkKPAdd &&
		state&gdkControlMask != 0 && state&otherMods == 0
}
