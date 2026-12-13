// Command mixyun is a terminal interface for Mixyun sharing the same core,
// library, settings, credential store, and lyrics sources without MyGo or a GPU.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/fzn0x/mixmusic/internal/core/datalock"
	"github.com/fzn0x/mixmusic/internal/core/mpris"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/tui"
)

var version = "0.9.1"

func main() {
	flags := flag.NewFlagSet("mixyun", flag.ExitOnError)
	showVersion := flags.Bool("version", false, "print mixyun version and exit")
	flags.Parse(os.Args[1:])
	if *showVersion {
		fmt.Printf("mixyun %s\n", version)
		return
	}

	// Keep stderr logs from corrupting the terminal UI while running.
	log.SetOutput(io.Discard)

	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "mixyun: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	dirs, err := paths.Resolve()
	if err != nil {
		return fmt.Errorf("resolving directories: %w", err)
	}

	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	lock, holder, err := datalock.Acquire(dirs.Data, datalock.KindTUI)
	var backend tui.Backend
	var mprisSrv *mpris.Server

	switch {
	case err == nil:
		defer lock.Close()
		sb, err := NewStandalone(dirs)
		if err != nil {
			return err
		}
		backend = sb
		// Start Linux MPRIS lazily in the background so D-Bus never delays
		// the first frame.
		go func() {
			srv, err := startMPRIS(sb, stopSignals)
			if err == nil && srv != nil {
				mprisSrv = srv
			}
		}()
		defer func() {
			if mprisSrv != nil {
				_ = mprisSrv.Close()
			}
		}()
	case errors.Is(err, datalock.ErrLocked):
		if holder.Kind == datalock.KindDesktop {
			addr := waitRemoteAddr(dirs.Data, holder.RemoteAddr)
			if addr == "" {
				return fmt.Errorf("Mixyun desktop (PID %d) is running, but its local remote server is not ready", holder.PID)
			}
			rb, err := NewRemoteBackend(ctx, dirs, addr)
			if err != nil {
				return err
			}
			backend = rb
		} else {
			return fmt.Errorf("another mixyun (PID %d) is already using %s", holder.PID, dirs.Data)
		}
	default:
		return err
	}

	screen, err := tcell.NewScreen()
	if err != nil {
		return fmt.Errorf("initializing terminal screen: %w", err)
	}
	if err := screen.Init(); err != nil {
		return fmt.Errorf("starting terminal screen: %w", err)
	}
	defer screen.Fini()

	app := tui.New(tui.Options{
		Screen:  screen,
		SyncOut: os.Stdout,
		Backend: backend,
		Locale:  paths.Locale(dirs.Data),
	})
	return app.Run(ctx)
}

func waitRemoteAddr(dataDir, initial string) string {
	if initial != "" {
		return initial
	}
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if info, err := datalock.ReadInfo(dataDir); err == nil && info.RemoteAddr != "" {
			return info.RemoteAddr
		}
		time.Sleep(100 * time.Millisecond)
	}
	return ""
}

func startMPRIS(sb *StandaloneBackend, quit context.CancelFunc) (*mpris.Server, error) {
	stateOf := func(st tui.Snapshot) mpris.State {
		ms := mpris.State{
			Playing:  st.Playing,
			HasTrack: st.Track != nil,
			Position: st.Position,
			Duration: st.Duration,
			Volume:   st.Volume,
			Muted:    st.Muted,
			Shuffle:  st.Shuffle,
			Repeat:   string(st.Repeat),
		}
		if st.Track != nil {
			ms.TrackID = st.Track.ID
			ms.Title = st.Track.Title
			for _, ar := range st.Track.Artists {
				ms.Artists = append(ms.Artists, ar.Name)
			}
			if st.Track.Album != nil {
				ms.Album = st.Track.Album.Name
			}
		}
		return ms
	}

	srv, err := mpris.Start(mpris.Handlers{
		Play:      sb.Play,
		Pause:     sb.Pause,
		PlayPause: sb.Toggle,
		Stop:      sb.Pause,
		Next:      sb.Next,
		Previous:  sb.Previous,
		Seek: func(off time.Duration) {
			pos := sb.Snapshot().Position + off
			if pos < 0 {
				pos = 0
			}
			sb.Seek(pos)
		},
		SetPosition: sb.Seek,
		SetVolume:   sb.SetVolume,
		SetShuffle:  sb.SetShuffle,
		SetRepeat: func(mode string) {
			// Cycle until matching mode (at most 3 steps).
			want := player.Repeat(mode)
			for i := 0; i < 3 && sb.Snapshot().Repeat != want; i++ {
				sb.CycleRepeat()
			}
		},
		Quit:  quit,
		State: func() mpris.State { return stateOf(sb.Snapshot()) },
	})
	if err != nil || srv == nil {
		return nil, err
	}
	sb.SetReportHook(func(now player.Now) {
		srv.Update(stateOf(sb.Snapshot()))
	})
	return srv, nil
}
