//go:build linux

// Package mpris exposes Mixyun TUI over the Linux MPRIS2 D-Bus interface
// (org.mpris.MediaPlayer2) using pure Go godbus/dbus so media keys and status
// bars (waybar, polybar, playerctl) can inspect and control playback.
package mpris

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	objectPath    = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	ifaceRoot     = "org.mpris.MediaPlayer2"
	ifacePlayer   = "org.mpris.MediaPlayer2.Player"
	baseBusName   = "org.mpris.MediaPlayer2.mixyun"
	trackIDPrefix = "/org/mpris/MediaPlayer2/mixyun/track/"
)

// State is the player state mirrored over MPRIS2.
type State struct {
	Playing  bool
	HasTrack bool
	TrackID  string
	Title    string
	Artists  []string
	Album    string
	Position time.Duration
	Duration time.Duration
	Volume   float64
	Muted    bool
	Shuffle  bool
	Repeat   string // "off", "all", "one"
}

// Handlers receives MPRIS2 control requests from D-Bus clients.
type Handlers struct {
	Play        func()
	Pause       func()
	PlayPause   func()
	Stop        func()
	Next        func()
	Previous    func()
	Seek        func(offset time.Duration)
	SetPosition func(pos time.Duration)
	SetVolume   func(vol float64)
	SetShuffle  func(on bool)
	SetRepeat   func(mode string)
	Quit        func()
	State       func() State
}

// Server owns a D-Bus connection exporting the MPRIS2 interfaces.
type Server struct {
	mu      sync.Mutex
	conn    *dbus.Conn
	props   *prop.Properties
	busName string
	h       Handlers
	closed  bool
}

// Start connects to the session D-Bus and registers the MPRIS2 player.
// If no session bus is available (e.g. headless SSH), Start returns (nil, nil).
func Start(h Handlers) (*Server, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, nil
	}
	busName := baseBusName
	reply, err := conn.RequestName(busName, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		busName = fmt.Sprintf("%s.instance%d", baseBusName, os.Getpid())
		if _, err = conn.RequestName(busName, dbus.NameFlagDoNotQueue); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}

	s := &Server{
		conn:    conn,
		busName: busName,
		h:       h,
	}

	root := &rootObj{s: s}
	player := &playerObj{s: s}

	if err := conn.Export(root, objectPath, ifaceRoot); err != nil {
		_ = conn.Close()
		return nil, err
	}
	playerMethods := map[string]any{
		"Next":        player.Next,
		"Previous":    player.Previous,
		"Pause":       player.Pause,
		"PlayPause":   player.PlayPause,
		"Stop":        player.Stop,
		"Play":        player.Play,
		"Seek":        player.seekBy,
		"SetPosition": player.SetPosition,
		"OpenUri":     player.OpenUri,
	}
	if err := conn.ExportMethodTable(playerMethods, objectPath, ifacePlayer); err != nil {
		_ = conn.Close()
		return nil, err
	}

	st := State{}
	if h.State != nil {
		st = h.State()
	}

	propsSpec := prop.Map{
		ifaceRoot: {
			"CanQuit":             {Value: true, Writable: false, Emit: prop.EmitTrue},
			"CanRaise":            {Value: false, Writable: false, Emit: prop.EmitTrue},
			"HasTrackList":        {Value: false, Writable: false, Emit: prop.EmitTrue},
			"Identity":            {Value: "Mixyun", Writable: false, Emit: prop.EmitTrue},
			"DesktopEntry":        {Value: "mixyun", Writable: false, Emit: prop.EmitTrue},
			"SupportedUriSchemes": {Value: []string{}, Writable: false, Emit: prop.EmitTrue},
			"SupportedMimeTypes":  {Value: []string{}, Writable: false, Emit: prop.EmitTrue},
		},
		ifacePlayer: {
			"PlaybackStatus": {Value: playbackStatus(st), Writable: false, Emit: prop.EmitTrue},
			"LoopStatus": {
				Value:    loopStatus(st.Repeat),
				Writable: true,
				Emit:     prop.EmitTrue,
				Callback: func(c *prop.Change) *dbus.Error {
					if v, ok := c.Value.(string); ok && s.h.SetRepeat != nil {
						switch v {
						case "Track":
							s.h.SetRepeat("one")
						case "Playlist":
							s.h.SetRepeat("all")
						default:
							s.h.SetRepeat("off")
						}
					}
					return nil
				},
			},
			"Rate": {Value: float64(1.0), Writable: false, Emit: prop.EmitTrue},
			"Shuffle": {
				Value:    st.Shuffle,
				Writable: true,
				Emit:     prop.EmitTrue,
				Callback: func(c *prop.Change) *dbus.Error {
					if v, ok := c.Value.(bool); ok && s.h.SetShuffle != nil {
						s.h.SetShuffle(v)
					}
					return nil
				},
			},
			"Metadata": {Value: buildMetadata(st), Writable: false, Emit: prop.EmitTrue},
			"Volume": {
				Value:    effectiveVol(st),
				Writable: true,
				Emit:     prop.EmitTrue,
				Callback: func(c *prop.Change) *dbus.Error {
					if v, ok := c.Value.(float64); ok && s.h.SetVolume != nil {
						if v < 0 {
							v = 0
						}
						if v > 1 {
							v = 1
						}
						s.h.SetVolume(v)
					}
					return nil
				},
			},
			"Position":      {Value: st.Position.Microseconds(), Writable: false, Emit: prop.EmitFalse},
			"MinimumRate":   {Value: float64(0.5), Writable: false, Emit: prop.EmitTrue},
			"MaximumRate":   {Value: float64(3.0), Writable: false, Emit: prop.EmitTrue},
			"CanGoNext":     {Value: true, Writable: false, Emit: prop.EmitTrue},
			"CanGoPrevious": {Value: true, Writable: false, Emit: prop.EmitTrue},
			"CanPlay":       {Value: true, Writable: false, Emit: prop.EmitTrue},
			"CanPause":      {Value: true, Writable: false, Emit: prop.EmitTrue},
			"CanSeek":       {Value: true, Writable: false, Emit: prop.EmitTrue},
			"CanControl":    {Value: true, Writable: false, Emit: prop.EmitTrue},
		},
	}

	props, err := prop.Export(conn, objectPath, propsSpec)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	s.props = props

	node := &introspect.Node{
		Name: string(objectPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{
				Name:       ifaceRoot,
				Methods:    introspect.Methods(root),
				Properties: props.Introspection(ifaceRoot),
			},
			{
				Name: ifacePlayer,
				Methods: append(introspect.Methods(player), introspect.Method{
					Name: "Seek",
					Args: []introspect.Arg{{Name: "Offset", Type: "x", Direction: "in"}},
				}),
				Properties: props.Introspection(ifacePlayer),
			},
		},
	}
	_ = conn.Export(introspect.NewIntrospectable(node), objectPath, "org.freedesktop.DBus.Introspectable")
	return s, nil
}

// Update pushes updated player properties to D-Bus listeners.
func (s *Server) Update(st State) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.props == nil {
		return
	}
	s.props.SetMust(ifacePlayer, "PlaybackStatus", playbackStatus(st))
	s.props.SetMust(ifacePlayer, "LoopStatus", loopStatus(st.Repeat))
	s.props.SetMust(ifacePlayer, "Shuffle", st.Shuffle)
	s.props.SetMust(ifacePlayer, "Volume", effectiveVol(st))
	s.props.SetMust(ifacePlayer, "Position", st.Position.Microseconds())
	s.props.SetMust(ifacePlayer, "Metadata", buildMetadata(st))
}

// Close releases the D-Bus name and closes the connection.
func (s *Server) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	_, _ = s.conn.ReleaseName(s.busName)
	return s.conn.Close()
}

type rootObj struct{ s *Server }

func (r *rootObj) Raise() *dbus.Error { return nil }
func (r *rootObj) Quit() *dbus.Error {
	if r.s.h.Quit != nil {
		r.s.h.Quit()
	}
	return nil
}

type playerObj struct{ s *Server }

func (p *playerObj) Next() *dbus.Error {
	if p.s.h.Next != nil {
		p.s.h.Next()
	}
	return nil
}

func (p *playerObj) Previous() *dbus.Error {
	if p.s.h.Previous != nil {
		p.s.h.Previous()
	}
	return nil
}

func (p *playerObj) Pause() *dbus.Error {
	if p.s.h.Pause != nil {
		p.s.h.Pause()
	}
	return nil
}

func (p *playerObj) PlayPause() *dbus.Error {
	if p.s.h.PlayPause != nil {
		p.s.h.PlayPause()
	}
	return nil
}

func (p *playerObj) Stop() *dbus.Error {
	if p.s.h.Stop != nil {
		p.s.h.Stop()
	}
	return nil
}

func (p *playerObj) Play() *dbus.Error {
	if p.s.h.Play != nil {
		p.s.h.Play()
	}
	return nil
}

func (p *playerObj) seekBy(offsetUs int64) *dbus.Error {
	if p.s.h.Seek != nil {
		p.s.h.Seek(time.Duration(offsetUs) * time.Microsecond)
	}
	return nil
}

func (p *playerObj) SetPosition(_ dbus.ObjectPath, posUs int64) *dbus.Error {
	if p.s.h.SetPosition != nil && posUs >= 0 {
		p.s.h.SetPosition(time.Duration(posUs) * time.Microsecond)
	}
	return nil
}

func (p *playerObj) OpenUri(_ string) *dbus.Error { return nil }

func playbackStatus(st State) string {
	if !st.HasTrack {
		return "Stopped"
	}
	if st.Playing {
		return "Playing"
	}
	return "Paused"
}

func loopStatus(repeat string) string {
	switch repeat {
	case "one":
		return "Track"
	case "all":
		return "Playlist"
	default:
		return "None"
	}
}

func effectiveVol(st State) float64 {
	if st.Muted {
		return 0
	}
	return st.Volume
}

func buildMetadata(st State) map[string]dbus.Variant {
	if !st.HasTrack {
		return map[string]dbus.Variant{
			"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/org/mpris/MediaPlayer2/TrackList/NoTrack")),
		}
	}
	sanitized := sanitizeTrackID(st.TrackID)
	meta := map[string]dbus.Variant{
		"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath(trackIDPrefix + sanitized)),
		"mpris:length":  dbus.MakeVariant(st.Duration.Microseconds()),
		"xesam:title":   dbus.MakeVariant(st.Title),
	}
	if len(st.Artists) > 0 {
		meta["xesam:artist"] = dbus.MakeVariant(st.Artists)
	}
	if st.Album != "" {
		meta["xesam:album"] = dbus.MakeVariant(st.Album)
	}
	return meta
}

func sanitizeTrackID(id string) string {
	if id == "" {
		return "current"
	}
	out := make([]byte, 0, len(id))
	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			out = append(out, c)
		} else {
			out = append(out, '_')
		}
	}
	return string(out)
}
