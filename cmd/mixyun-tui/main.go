// Command mixyun is a terminal interface for Mixyun sharing the same core,
// library, settings, credential store, and lyrics sources without MyGo or a GPU.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/fzn0x/mixmusic/internal/bilibili"
	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/datalock"
	"github.com/fzn0x/mixmusic/internal/core/mpris"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/tui"
)

var version = "0.9.2"

func main() {
	args := os.Args[1:]
	daemon := false
	if len(args) > 0 {
		switch args[0] {
		case "--version", "-version":
			fmt.Printf("mixyun %s\n", version)
			return
		case "--help", "-help", "-h", "help":
			fmt.Print(usage)
			return
		case "daemon", "tui":
			if len(args) != 1 {
				fmt.Fprint(os.Stderr, usage)
				os.Exit(2)
			}
			daemon = args[0] == "daemon"
		default:
			os.Exit(command(context.Background(), args, os.Stdout, os.Stderr))
		}
	}
	// Keep stderr logs from corrupting the terminal UI while running.
	log.SetOutput(io.Discard)

	if err := run(daemon); err != nil {
		fmt.Fprintf(os.Stderr, "mixyun: %v\n", err)
		os.Exit(1)
	}
}

func run(daemon bool) error {
	dirs, err := paths.Resolve()
	if err != nil {
		return fmt.Errorf("resolving directories: %w", err)
	}

	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	lock, holder, err := datalock.Acquire(dirs.Data, datalock.KindTUI)
	var backend tui.Backend

	switch {
	case err == nil:
		defer lock.Close()
		sb, err := NewStandalone(dirs)
		if err != nil {
			return err
		}
		backend = sb
		kind := datalock.KindTUI
		if daemon {
			kind = "daemon"
		}
		clients := control.Clients{NetEase: sb.getNetEase, YouTube: sb.getYouTube, Spotify: sb.getSpotify, Navidrome: sb.getNavidrome, Jellyfin: sb.jellyfinLookupNative, Local: func() []media.Track {
			if index := sb.getLocalFiles(); index != nil {
				return index.Tracks()
			}
			return nil
		}, Library: func() []media.Track {
			liked := sb.library.Liked()
			recent := sb.library.RecentTracks(100)
			out := make([]media.Track, 0, len(liked)+len(recent))
			out = append(out, liked...)
			out = append(out, recent...)
			return out
		}, Plugins: sb.PluginSources()}
		lookup := func(ctx context.Context, source media.Source, id string) (media.Track, error) {
			if _, _, ok := media.ParsePluginSource(source); ok {
				sb.syncPlugins()
			}
			return clients.Lookup(ctx, source, id)
		}
		stop, listenErr := control.Listen(dirs.Data, kind, control.Service{Player: sb.player, Settings: sb.Settings, Search: sb.terminalSearch, PluginSources: sb.PluginSources(), Lookup: lookup, Lyrics: lyricSource(sb),
			Playlists: func() []media.Playlist { return sb.library.Playlists() },
			Playlist:  func(id string) (media.Playlist, error) { return sb.library.Playlist(id) },
			Parts: func(ctx context.Context, source media.Source, id string) ([]media.Track, error) {
				if source != media.SourceBilibili {
					return nil, media.ErrBadID
				}
				return bilibili.Parts(ctx, id)
			},
		})
		if listenErr != nil {
			if daemon {
				sb.Flush()
				return listenErr
			}
			fmt.Fprintln(os.Stderr, "mixyun: terminal control:", listenErr)
		} else {
			sb.stopControl = stop
			defer stop()
		}
		// Keep the first frame independent of D-Bus startup.
		ready := make(chan *mpris.Server, 1)
		go func() {
			srv, _ := startMPRIS(sb, stopSignals)
			ready <- srv
		}()
		defer func() {
			if srv := <-ready; srv != nil {
				_ = srv.Close()
			}
		}()
		if daemon {
			sb.syncPlugins()
			<-ctx.Done()
			return sb.Flush()
		}
	case errors.Is(err, datalock.ErrLocked):
		if daemon {
			return fmt.Errorf("player already running (PID %d)", holder.PID)
		}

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

// lyricSource serves the terminal's lyrics through the existing lyrics
// service, with the offset the TUI applies to them, before the translation
// and romanization the TUI's own display adds: the CLI reads the current
// line alone, so a translation service is neither asked nor waited for.
func lyricSource(sb *StandaloneBackend) func(context.Context, media.Track) (control.LyricSource, error) {
	return func(ctx context.Context, t media.Track) (control.LyricSource, error) {
		l, _, err := sb.lyricsOf(ctx, t)
		if err != nil {
			return control.LyricSource{}, err
		}
		return control.LyricSource{Lyrics: l, OffsetMs: sb.Settings().Lyrics.LyricsOffset}, nil
	}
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
