package control

import (
	"context"
	"errors"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// LocalLibrary writes only Mixyun's library. Desktop sync and third-party
// playlist APIs are deliberately outside this interface.
type LocalLibrary interface {
	IsLiked(string) bool
	SetLiked(media.Track, bool) error
	CreatePlaylist(string, string, []media.Track) (media.Playlist, error)
	AddToPlaylist(string, []media.Track) error
	Playlist(string) (media.Playlist, error)
}

type Device struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
}

func (r Request) validateLibraryAudio() (bool, error) {
	bad := errors.New("invalid library or audio arguments")
	arg := r.Argument
	switch r.Command {
	case "like", "unlike", "liked", "playlist-add":
		if r.Command == "playlist-add" {
			if _, err := playlistKey(arg); err != nil {
				return true, err
			}
		} else if arg != "" {
			return true, bad
		}
		if r.ID != "" {
			if _, _, err := media.ParseID(r.ID); err != nil {
				return true, err
			}
		}
		r.ID = ""
	case "playlist-create":
		if strings.TrimSpace(arg) == "" || len(arg) > 512 || strings.ContainsAny(arg, "\r\n\t") {
			return true, errors.New("provide a single-line playlist title up to 512 bytes")
		}
	case "auto-pause":
		if arg != "" && arg != "on" && arg != "off" {
			return true, errors.New("auto-pause must be on or off")
		}
	case "quality":
		if arg != "" && arg != "best" && arg != "saver" {
			return true, errors.New("quality must be best or saver")
		}
	case "devices":
		if arg != "" {
			return true, bad
		}
	case "device":
		if strings.TrimSpace(arg) == "" {
			return true, errors.New("provide an output device ID or default")
		}
	default:
		if arg != "" {
			return false, bad
		}
		return false, nil
	}
	if r != (Request{Command: r.Command, Argument: arg}) {
		return true, bad
	}
	return true, nil
}

func (svc Service) editLocal(r Request, t media.Track) (Response, error) {
	out := Response{Tracks: []Track{}}
	l := svc.Local
	if l == nil {
		return out, errors.New("local library unavailable")
	}
	if r.Command != "playlist-create" {
		if svc.AsSong != nil {
			t = svc.AsSong(t)
		}
		out.Tracks = append(out.Tracks, describe(t))
	}
	var pl media.Playlist
	var err error
	switch r.Command {
	case "playlist-create":
		pl, err = l.CreatePlaylist(r.Argument, "", nil)
	case "playlist-add":
		var key string
		key, err = playlistKey(r.Argument)
		if err != nil {
			return out, err
		}
		if err := l.AddToPlaylist(key, []media.Track{t}); err != nil {
			return out, err
		}
		pl, err = l.Playlist(key)
	default:
		liked := l.IsLiked(t.ID)
		if r.Command != "liked" && liked != (r.Command == "like") {
			liked = r.Command == "like"
			if err := l.SetLiked(t, liked); err != nil {
				return out, err
			}
		}
		out.Liked = &liked
		return out, nil
	}
	if err != nil {
		return out, err
	}
	summary := summarize(pl)
	summary.TrackCount = len(pl.Tracks)
	out.Playlist = &summary
	return out, nil
}

func (svc Service) audioSettings(ctx context.Context, r Request) (Response, error) {
	out := Response{Tracks: []Track{}}
	if svc.Settings == nil || r.Argument != "" && svc.UpdateAudio == nil {
		return out, errors.New("audio settings unavailable")
	}
	if r.Command == "auto-pause" {
		if r.Argument != "" {
			if err := svc.UpdateAudio(func(s *settings.Settings) { s.AutoPause = r.Argument == "on" }); err != nil {
				return out, err
			}
		}
		enabled := svc.Settings().AutoPause
		out.AutoPause = &enabled
		return out, nil
	}
	if r.Command == "quality" {
		if r.Argument != "" {
			if err := svc.UpdateAudio(func(s *settings.Settings) { s.Quality = settings.Quality(r.Argument) }); err != nil {
				return out, err
			}
		}
		out.Quality = svc.Settings().Quality
		return out, nil
	}
	var chosen settings.OutputDevice
	if r.Argument != "default" {
		if svc.Devices == nil {
			return out, errors.New("device list unavailable")
		}
		devices, err := svc.Devices(ctx)
		if err != nil {
			return out, err
		}
		out.Devices = devices
		for _, d := range devices {
			if d.ID == r.Argument {
				chosen.ID, chosen.Name = d.ID, d.Name
				break
			}
		}
		if r.Command == "device" && chosen.ID == "" {
			return out, errors.New("unknown output device: check devices")
		}
	}
	if r.Command == "device" {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if err := svc.UpdateAudio(func(s *settings.Settings) {
			if chosen.ID != s.OutputDevice.ID {
				s.OutputDevice = chosen
			}
		}); err != nil {
			return out, err
		}
	}
	d := svc.Settings().OutputDevice
	out.Output = &d
	return out, nil
}
