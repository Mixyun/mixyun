package pluginsources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// Provider implements a source whose existing recording IDs and account
// belong to the host. Only the plugin's own namespace is addressable.
type Provider func(context.Context, string, any) (json.RawMessage, error)

type providerEntry struct {
	call    Provider
	measure Measure
}

var ErrProviderMissing = errors.New("source disabled")

// StartProviders starts a host with no registered services. Detached catalog
// clients can also be used without a plugin runtime.
func (r *Registry) StartProviders(changed func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.providers != nil {
		return
	}
	r.providers = make(map[string]*providerEntry)
	r.providersChanged = changed
}

func (r *Registry) RegisterProvider(id string, call Provider, observer ...Measure) (func(), error) {
	key := id
	if id == "youtube-music" {
		key = settings.SourceYouTubeMusic
	}
	if call == nil || !slices.Contains(settings.MusicSources, key) {
		return nil, errors.New("unknown source namespace")
	}
	r.mu.Lock()
	if r.providers == nil || r.providers[key] != nil {
		r.mu.Unlock()
		return nil, errors.New("source namespace unavailable")
	}
	entry := &providerEntry{call: call}
	if len(observer) > 0 {
		entry.measure = observer[0]
	}
	r.providers[key] = entry
	r.revision++
	changed := r.providersChanged
	r.mu.Unlock()
	if changed != nil {
		changed()
	}
	return sync.OnceFunc(func() {
		r.mu.Lock()
		delete(r.providers, key)
		r.revision++
		r.mu.Unlock()
		if changed != nil {
			changed()
		}
	}), nil
}

// CallProvider runs the plugin without holding the registry lock. An
// in-flight answer from a removed or replaced plugin must be discarded.
func (r *Registry) CallProvider(ctx context.Context, key, method string, input, output any) error {
	return r.callProvider(ctx, key, method, input, output, nil)
}

func (r *Registry) callProvider(ctx context.Context, key, method string, input, output any, validate func() error) (err error) {
	r.mu.RLock()
	entry := r.providers[key]
	r.mu.RUnlock()
	if entry == nil {
		return ErrProviderMissing
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	defer entry.measure.start("provider")(&err)
	data, err := entry.call(ctx, method, input)
	if err != nil {
		return err
	}
	r.mu.RLock()
	current := r.providers[key]
	r.mu.RUnlock()
	if current != entry {
		return ErrProviderMissing
	}
	if len(data) > 16<<20 || bytes.Equal(data, []byte("null")) {
		return errors.New("invalid provider response")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := json.Unmarshal(data, output); err != nil {
		return err
	}
	if validate != nil {
		return validate()
	}
	return nil
}

func (r *Registry) Managed() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.providers != nil
}

// WithProviders derives visibility from the live plugins on this machine.
func (r *Registry) WithProviders(st settings.Settings) settings.Settings {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.providers != nil {
		st.SourcesOff = slices.DeleteFunc(slices.Clone(settings.MusicSources), func(key string) bool { return r.providers[key] != nil })
	}
	return st
}

// Playback asks the source how to play the selected recording. A plugin
// cannot redirect the host to a different file, credential or recording.
func (r *Registry) Playback(ctx context.Context, track media.Track, st settings.Settings, streamOnly bool) (string, error) {
	src := track.RecordingSource()
	key := src.Info().Setting
	if key == "" || !r.Managed() {
		return "", nil
	}
	if !st.TrackOn(track) {
		return "", ErrProviderMissing
	}
	if src == media.SourceYouTube && track.Video && !track.IsEpisode() && st.SourceOn(settings.SourceYouTube) {
		key = settings.SourceYouTube
	}
	input := map[string]any{"id": track.ID, "video": track.Video, "episode": track.IsEpisode(), "mode": st.SpotifyPlayback, "streamOnly": streamOnly, "matching": st.SourceOn(settings.SourceYouTubeMusic)}
	var route string
	if track.IsEpisode() {
		err := r.callProvider(ctx, settings.SourcePodcasts, "resolve", input, &route, func() error {
			if route == "youtube-music" {
				route = settings.SourceYouTubeMusic
			}
			if route != key {
				return errors.New("invalid episode source")
			}
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	err := r.callProvider(ctx, key, "resolve", input, &route, func() error {
		if src == media.SourceSpotify {
			switch route {
			case "connect", "here":
				if !streamOnly && string(st.SpotifyPlayback) == route {
					return nil
				}
			case "match":
				if (streamOnly || st.SpotifyPlayback == settings.SpotifyPlaybackMatch) && !track.IsEpisode() && st.SourceOn(settings.SourceYouTubeMusic) {
					return nil
				}
			}
		} else if route == src.Info().Prefix {
			return nil
		}
		return errors.New("invalid playback route for source")
	})
	if err != nil {
		return "", err
	}
	return route, nil
}
