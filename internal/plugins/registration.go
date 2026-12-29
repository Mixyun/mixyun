package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/grafana/sobek"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/lyrics"
)

// Read the SDK declaration once on the owning loop. Only the selected
// functions survive registration, never the mutable declaration object.
type sourceGroup struct {
	vm  *sobek.Runtime
	obj *sobek.Object
}

func (g sourceGroup) group(key string) sourceGroup {
	var obj *sobek.Object
	if g.obj != nil {
		v := g.obj.Get(key)
		if v != nil && !sobek.IsUndefined(v) && !sobek.IsNull(v) {
			obj, _ = v.(*sobek.Object)
			if obj == nil || obj.ClassName() != "Object" {
				panic(g.vm.NewTypeError(key + " must be an object"))
			}
		}
	}
	return sourceGroup{g.vm, obj}
}

func (g sourceGroup) optional(operation string) jsFunc {
	if g.obj == nil {
		return nil
	}
	key := operation[strings.LastIndexByte(operation, '.')+1:]
	v := g.obj.Get(key)
	if v == nil || sobek.IsUndefined(v) || sobek.IsNull(v) {
		return nil
	}
	fn, ok := sobek.AssertFunction(v)
	if !ok {
		panic(g.vm.NewTypeError(operation + " must be a function"))
	}
	return fn
}

func (g sourceGroup) required(operation string) jsFunc {
	fn := g.optional(operation)
	if fn == nil {
		panic(g.vm.NewTypeError(operation + " is required"))
	}
	return fn
}

func (g sourceGroup) text(key string) string {
	text, ok := g.obj.Get(key).(sobek.String)
	if !ok {
		panic(g.vm.NewTypeError(key + " must be a string"))
	}
	return text.String()
}

func (pl *plugin) registerSource(v sobek.Value) (func(), error) {
	if pl.stopping {
		return nil, errStopped
	}
	if !pl.hasPermission("network") || !pl.hasPermission("playback") {
		return nil, errors.New("a music source needs the plugin's \"network\" and \"playback\" permissions")
	}

	obj, ok := v.(*sobek.Object)
	if !ok || obj.ClassName() != "Object" {
		return nil, errors.New("expected a music source object")
	}
	source := sourceGroup{pl.vm, obj}
	id, name := source.text("id"), source.text("name")
	if !nameRe.MatchString(id) {
		return nil, fmt.Errorf("source %q is not lowercase letters, digits and dashes", id)
	}
	var hosts []string
	pl.toGo(obj.Get("hosts"), &hosts)
	opts := pluginsources.Options{Measure: pl.measure}
	if value := obj.Get(pluginsources.OpSelectQuality); value != nil && !sobek.IsUndefined(value) {
		if value.ExportType() != reflect.TypeOf(false) {
			return nil, errors.New("selectQuality must be a boolean")
		}
		opts.SelectQuality = value.ToBoolean()
	}
	searchFn := source.required(pluginsources.OpSearch)
	resolveFn := source.required(pluginsources.OpResolve)
	search := func(ctx context.Context, query, cursor string) (pluginsources.SearchPage, error) {
		out, err := pl.callJSON(ctx, searchFn, query, pageOptions(pluginsources.MaxSearchTracks, cursor))
		if err != nil {
			return pluginsources.SearchPage{}, err
		}
		var page pluginsources.SearchPage
		if err := json.Unmarshal([]byte(out), &page.Tracks); err != nil {
			if err := json.Unmarshal([]byte(out), &page); err != nil {
				return pluginsources.SearchPage{}, fmt.Errorf("invalid source search results: %w", err)
			}
		}
		if page.Tracks == nil && page.Playlists == nil {
			return pluginsources.SearchPage{}, errors.New("missing search results")
		}
		return page, nil
	}
	resolve := func(ctx context.Context, track media.Track) (pluginsources.Audio, error) {
		out, err := pl.callJSON(ctx, resolveFn, track, map[string]string{"quality": pluginsources.Quality(ctx)})
		if err != nil {
			return pluginsources.Audio{}, err
		}
		var raw struct {
			URL           string            `json:"url"`
			QualityReport json.RawMessage   `json:"qualityReport"`
			MimeType      string            `json:"mimeType"`
			Mime          string            `json:"mime"`
			Headers       map[string]string `json:"headers"`
			TrackID       string            `json:"trackId"`
			Title         string            `json:"title"`
			DurationMs    int64             `json:"durationMs"`
		}
		if err := json.Unmarshal([]byte(out), &raw); err != nil {
			return pluginsources.Audio{}, errors.New("the source's resolve returned no {url, mimeType}")
		}
		if raw.MimeType == "" {
			raw.MimeType = raw.Mime
		}
		// Optional diagnostics must never make otherwise valid audio unplayable.
		var report pluginsources.QualityReport
		if len(raw.QualityReport) > 0 && json.Unmarshal(raw.QualityReport, &report) != nil {
			report = pluginsources.QualityReport{}
		}
		return pluginsources.Audio{URL: raw.URL, MimeType: raw.MimeType, Headers: raw.Headers, Quality: report,
			TrackID: raw.TrackID, Title: raw.Title, DurationMs: raw.DurationMs}, nil
	}
	pl.bindCatalog(source, &opts)
	pl.bindAccount(source.group("auth"), &opts)
	pl.bindLibrary(source.group("library"), &opts)
	pl.bindDiscovery(source, &opts)

	pl.sourcesMu.Lock()
	if pl.ctx.Err() != nil {
		pl.sourcesMu.Unlock()
		return nil, errStopped
	}
	remove, err := pl.h.env.PluginSources().RegisterCatalog(pl.id, pl.name, id, name, hosts, search, resolve, opts)
	if err == nil {
		pl.sourceRemovers = append(pl.sourceRemovers, remove)
	}
	pl.sourcesMu.Unlock()
	if err != nil {
		return nil, err
	}
	pl.h.changed()
	return func() {
		remove()
		pl.h.changed()
	}, nil
}

func (pl *plugin) bindAccount(auth sourceGroup, opts *pluginsources.Options) {
	if auth.obj != nil {
		status := auth.required(pluginsources.OpAuthStatus)
		opts.Auth.Status = func(ctx context.Context) (pluginsources.AccountStatus, error) {
			// Older sources may return non-string IDs. Keep their profile usable
			// without treating a rounded number as a stable identity.
			result, err := sourceJSON[struct {
				pluginsources.AccountStatus
				ID json.RawMessage `json:"id"`
			}](pl, ctx, status)
			_ = json.Unmarshal(result.ID, &result.AccountStatus.ID)
			return result.AccountStatus, err
		}
		signOut := auth.required(pluginsources.OpAuthSignOut)
		opts.Auth.SignOut = func(ctx context.Context) error {
			_, err := pl.callJSON(ctx, signOut)
			return err
		}
	}
	qr := auth.group("qr")
	if qr.obj != nil {
		start := qr.required(pluginsources.OpAuthQRStart)
		opts.Auth.Start = func(ctx context.Context) (pluginsources.QRChallenge, error) {
			return sourceJSON[pluginsources.QRChallenge](pl, ctx, start)
		}
		poll := qr.required(pluginsources.OpAuthQRPoll)
		opts.Auth.Poll = func(ctx context.Context, key string) (pluginsources.QRResult, error) {
			return sourceJSON[pluginsources.QRResult](pl, ctx, poll, key)
		}
	}
}

func (pl *plugin) bindLibrary(library sourceGroup, opts *pluginsources.Options) {
	if lists := library.optional(pluginsources.OpLibraryPlaylists); lists != nil {
		opts.Playlists = func(ctx context.Context) ([]media.Playlist, error) {
			return sourceJSON[[]media.Playlist](pl, ctx, lists)
		}
	}
	if liked := library.optional(pluginsources.OpLibraryLiked); liked != nil {
		opts.Liked = func(ctx context.Context) ([]media.Track, error) {
			return sourceJSON[[]media.Track](pl, ctx, liked)
		}
	}
	if read := library.optional(pluginsources.OpLibraryLikedPage); read != nil {
		opts.LikedPage = func(ctx context.Context, cursor string) (pluginsources.LikedPage, error) {
			return sourceJSON[pluginsources.LikedPage](pl, ctx, read, pageOptions(pluginsources.MaxLikedPage, cursor))
		}
	}
	if write := library.optional(pluginsources.OpLibrarySetLiked); write != nil {
		pl.requirePermission("library.likes.write")
		opts.SetLiked = func(ctx context.Context, id string, liked bool, account string) error {
			_, err := pl.callJSON(ctx, write, id, liked, account)
			return err
		}
	}
}

func (pl *plugin) bindCatalog(source sourceGroup, opts *pluginsources.Options) {
	if lyricsFn := source.optional(pluginsources.OpLyrics); lyricsFn != nil {
		opts.Lyrics = func(ctx context.Context, track media.Track) (lyrics.Lyrics, error) {
			out, err := pl.callJSON(ctx, lyricsFn, track)
			if err != nil {
				return lyrics.Lyrics{}, err
			}
			return pl.lyricsFromJSON(out)
		}
	}
	if fn := source.optional(pluginsources.OpAlbum); fn != nil {
		opts.Album = func(ctx context.Context, id string) (media.Album, error) {
			return sourceJSON[media.Album](pl, ctx, fn, id)
		}
	}
	if fn := source.optional(pluginsources.OpArtist); fn != nil {
		opts.Artist = func(ctx context.Context, id string) (media.Artist, error) {
			return sourceJSON[media.Artist](pl, ctx, fn, id)
		}
	}
	if fn := source.optional(pluginsources.OpPlaylist); fn != nil {
		opts.Playlist = func(ctx context.Context, id string) (media.Playlist, error) {
			return sourceJSON[media.Playlist](pl, ctx, fn, id)
		}
	}
	if radioFn := source.optional(pluginsources.OpRadio); radioFn != nil {
		opts.Radio = func(ctx context.Context, track media.Track) ([]media.Track, error) {
			out, err := pl.callJSON(ctx, radioFn, track)
			if err != nil {
				return nil, err
			}
			return decodeTracks("radio", out)
		}
	}
	if suggestionsFn := source.optional(pluginsources.OpSuggestions); suggestionsFn != nil {
		opts.Suggestions = func(ctx context.Context, query string) (media.Suggestions, error) {
			out, err := pl.callJSON(ctx, suggestionsFn, query)
			if err != nil {
				return media.Suggestions{}, err
			}
			return decodeSuggestions(out)
		}
	}
	if read := source.optional(pluginsources.OpPlaylistPage); read != nil {
		opts.PlaylistPage = func(ctx context.Context, id, cursor string) (pluginsources.PlaylistPage, error) {
			return sourceJSON[pluginsources.PlaylistPage](pl, ctx, read, id, pageOptions(pluginsources.MaxPlaylistPage, cursor))
		}
	}

	if comments := source.optional(pluginsources.OpComments); comments != nil {
		opts.Comments = func(ctx context.Context, id, cursor string) (pluginsources.CommentPage, error) {
			return sourceJSON[pluginsources.CommentPage](pl, ctx, comments, id, pageOptions(pluginsources.MaxComments, cursor))
		}
	}
}

func (pl *plugin) bindDiscovery(source sourceGroup, opts *pluginsources.Options) {
	if tags := source.optional(pluginsources.OpRoamTags); tags != nil {
		opts.RoamTags = func(ctx context.Context) ([]string, error) {
			return sourceJSON[[]string](pl, ctx, tags)
		}
	}
	if roam := source.optional(pluginsources.OpRoam); roam != nil {
		opts.Roam = func(ctx context.Context, tag string) ([]media.Track, error) {
			out, err := pl.callJSON(ctx, roam, tag)
			if err != nil {
				return nil, err
			}
			return decodeTracks("roam", out)
		}
	}
	if home := source.optional(pluginsources.OpHome); home != nil {
		opts.Home = func(ctx context.Context) ([]pluginsources.HomeShelf, error) {
			return sourceJSON[[]pluginsources.HomeShelf](pl, ctx, home)
		}
	}
	if check := source.optional(pluginsources.OpAvailabilityBatch); check != nil {
		opts.AvailabilityBatch = func(ctx context.Context, ids []string) ([]pluginsources.Availability, error) {
			return sourceJSON[[]pluginsources.Availability](pl, ctx, check, ids)
		}
	}
	if batch := source.optional(pluginsources.OpMetadataBatch); batch != nil {
		opts.MetadataBatch = func(ctx context.Context, ids []string) ([]pluginsources.Metadata, error) {
			return sourceJSON[[]pluginsources.Metadata](pl, ctx, batch, ids)
		}
	}
	if single := source.optional(pluginsources.OpMetadata); single != nil && opts.MetadataBatch == nil {
		opts.Metadata = func(ctx context.Context, id string) (pluginsources.Metadata, error) {
			return sourceJSON[pluginsources.Metadata](pl, ctx, single, id)
		}
	}
}
