package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/grafana/sobek"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/volume"
)

// nameRe matches the names of pages, which are parts of their paths, and
// the IDs of what plugins add.
var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// api makes the API the plugin's activate function gets: api.js over the
// natives of the Go side.
func (pl *plugin) api() (sobek.Value, error) {
	build, err := pl.vm.RunScript("api.js", apiJS)
	if err != nil {
		return nil, err
	}
	fn, ok := sobek.AssertFunction(build)
	if !ok {
		return nil, fmt.Errorf("api.js is not a function")
	}
	return fn(sobek.Undefined(), pl.natives())
}

// natives are the functions of the Go side the API is built over. They
// run on the loop.
func (pl *plugin) natives() *sobek.Object {
	vm, h := pl.vm, pl.h
	env := h.env
	n := vm.NewObject()
	set := func(name string, fn any) {
		if err := n.Set(name, fn); err != nil {
			panic(err)
		}
	}
	tracks := func(v sobek.Value) []media.Track {
		var out []media.Track
		pl.toGo(v, &out)
		return out
	}
	track := func(v sobek.Value) media.Track {
		var out media.Track
		pl.toGo(v, &out)
		if out.ID == "" {
			panic(vm.NewTypeError("not a track"))
		}
		return out
	}
	function := func(v sobek.Value, what string) jsFunc {
		fn, ok := sobek.AssertFunction(v)
		if !ok {
			panic(vm.NewTypeError(what + " is not a function"))
		}
		return fn
	}
	name := func(v, what string) {
		if !nameRe.MatchString(v) {
			panic(vm.NewTypeError(fmt.Sprintf("%s %q is not lowercase letters, digits and dashes", what, v)))
		}
	}
	remover := func(remove func()) sobek.Value {
		return vm.ToValue(func(sobek.FunctionCall) sobek.Value {
			remove()
			return sobek.Undefined()
		})
	}

	set("version", env.Version())
	set("plugin", pl.id)

	// The player.
	set("playerState", func() sobek.Value { pl.requirePermission("playback"); return pl.fromGo(pl.playerState()) })
	set("play", func() { pl.requirePermission("playback"); h.p.Play() })
	set("pause", func() { pl.requirePermission("playback"); h.p.Pause() })
	set("toggle", func() { pl.requirePermission("playback"); h.p.Toggle() })
	set("next", func() { pl.requirePermission("playback"); h.p.Next() })
	set("previous", func() { pl.requirePermission("playback"); h.p.Previous() })
	set("seek", func(ms float64) {
		pl.requirePermission("playback")
		h.p.Seek(time.Duration(max(ms, 0) * float64(time.Millisecond)))
	})
	set("setVolume", func(v float64) { pl.requirePermission("playback"); h.p.SetVolume(min(max(v, 0), 1)) })
	set("playTracks", func(call sobek.FunctionCall) sobek.Value {
		pl.requirePermission("playback")
		h.p.PlayTracks(tracks(call.Argument(0)), int(call.Argument(1).ToInteger()))
		return sobek.Undefined()
	})
	set("playNext", func(v sobek.Value) { pl.requirePermission("playback"); h.p.PlayNext(tracks(v)) })
	set("enqueue", func(v sobek.Value) { pl.requirePermission("playback"); h.p.Enqueue(tracks(v)) })
	set("on", func(call sobek.FunctionCall) sobek.Value {
		pl.requirePermission("playback")
		return remover(pl.on(call.Argument(0).String(), function(call.Argument(1), "the listener")))
	})
	set("analyser", func() sobek.Value { pl.requirePermission("playback"); return pl.analyserObject() })

	// The catalog. A source callback that asks for a plugin source's album,
	// artist, playlist or radio would re-enter the source bridge on this
	// plugin's or another plugin's loop; refuse it before anything starts.
	catalog := func(op string, id string, work func(context.Context) (any, error)) sobek.Value {
		if pl.inSourceCallback() {
			if source, _, err := media.ParseID(id); err == nil {
				if _, _, ok := media.ParsePluginSource(source); ok {
					err := fmt.Errorf("api.catalog.%s: a plugin source callback cannot re-enter plugin source %q", op, id)
					return pl.async(func(context.Context) (any, error) { return nil, err })
				}
			}
		}
		return pl.async(work)
	}
	set("search", func(q string) sobek.Value {
		pl.requirePermission("network")
		return pl.async(func(ctx context.Context) (any, error) { return env.SearchBuiltin(ctx, q) })
	})
	set("album", func(id string) sobek.Value {
		pl.requirePermission("network")
		return catalog("album", id, func(ctx context.Context) (any, error) { return env.Album(ctx, id) })
	})
	set("artist", func(id string) sobek.Value {
		pl.requirePermission("network")
		return catalog("artist", id, func(ctx context.Context) (any, error) { return env.Artist(ctx, id) })
	})
	set("playlist", func(id string) sobek.Value {
		pl.requirePermission("network")
		return catalog("playlist", id, func(ctx context.Context) (any, error) { return env.Playlist(ctx, id) })
	})
	set("radio", func(v sobek.Value) sobek.Value {
		pl.requirePermission("network")
		t := track(v)
		return catalog("radio", t.ID, func(ctx context.Context) (any, error) { return env.Radio(ctx, t) })
	})
	set("lyrics", func(v sobek.Value) sobek.Value {
		pl.requirePermission("network")
		t := track(v)
		if h.ownsLyricsProvider(pl.id) || pl.inSourceCallback() {
			// A provider asking catalog.lyrics for its fallback gets only
			// Mixyun's own sources. No plugin is re-entered, directly or
			// through another plugin, and no in-flight state is shared.
			return pl.async(func(ctx context.Context) (any, error) {
				return env.Lyrics(ctx, t, true)
			})
		}
		// A plugin that only shows lyrics reads them as the app does,
		// including the memo the windows share.
		return pl.async(func(ctx context.Context) (any, error) { return env.Lyrics(ctx, t, false) })
	})

	// The lyrics providers the plugin contributes to the lyrics source
	// order. A provider's ID is the source's key, as "lrclib".
	set("registerLyricsProvider", func(call sobek.FunctionCall) sobek.Value {
		pl.requirePermission("network")
		id := call.Argument(0).String()
		name(id, "the lyrics provider's id")
		return remover(pl.registerLyricsProvider(id, call.Argument(1).String(),
			function(call.Argument(2), "the lyrics provider's query")))
	})

	// The library. The player hears of a dislike at once, as the
	// interface's own buttons tell it: liking a disliked track takes the
	// dislike back. Either call changes the queue when skipping disliked
	// songs is on, so both need the playback permission before anything
	// happens.
	set("isLiked", func(id string) bool { return env.IsLiked(id) })
	set("setLiked", func(v sobek.Value, liked bool) sobek.Value {
		pl.requirePermission("playback")
		t := track(v)
		if liked && env.IsDisliked(t.ID) {
			h.p.Disliked(t.ID, false)
		}
		return pl.async(func(ctx context.Context) (any, error) { return none{}, env.SetLiked(ctx, t, liked) })
	})
	set("isDisliked", func(id string) bool { return env.IsDisliked(id) })
	set("setDisliked", func(v sobek.Value, disliked bool) sobek.Value {
		pl.requirePermission("playback")
		t := track(v)
		h.p.Disliked(t.ID, disliked)
		return pl.async(func(ctx context.Context) (any, error) {
			err := env.SetDisliked(ctx, t, disliked)
			if err != nil {
				// The library keeps what it had: the player too.
				h.p.Disliked(t.ID, !disliked)
			}
			return none{}, err
		})
	})
	set("mixes", func() sobek.Value { return pl.fromGo(env.Mixes()) })
	set("createMix", func(title string, v sobek.Value) sobek.Value {
		ts := tracks(v)
		return pl.async(func(context.Context) (any, error) { return env.CreateMix(title, ts) })
	})

	// The interface.
	set("toast", func(message, tone string) { h.toast(message, tone) })
	set("navigate", func(path string) { h.navigate(path) })
	set("theme", func() sobek.Value { return pl.fromGo(themeJSON(h.currentTheme())) })
	set("addSidebarItem", func(id, label, icon, page string) sobek.Value {
		name(id, "the item's id")
		name(page, "the page")
		return remover(add(pl, &h.items, &SidebarItem{Plugin: pl.id, ID: pl.id + "." + id, Label: label, Icon: icon,
			Path: "/plugin/" + pl.id + "/" + page}))
	})
	set("addPage", func(call sobek.FunctionCall) sobek.Value {
		page := call.Argument(0).String()
		name(page, "the page")
		v := pl.newView(function(call.Argument(2), "the page's render"))
		return remover(add(pl, &h.pages, &Page{Plugin: pl.id, Name: page, Title: call.Argument(1).String(),
			Path: "/plugin/" + pl.id + "/" + page, View: v}))
	})
	set("addWidget", func(call sobek.FunctionCall) sobek.Value {
		id := call.Argument(0).String()
		name(id, "the widget's id")
		v := pl.newView(function(call.Argument(2), "the widget's render"))
		return remover(add(pl, &h.widgets, &Widget{Plugin: pl.id, ID: pl.id + "." + id, Title: call.Argument(1).String(), View: v}))
	})
	set("addTrackAction", func(call sobek.FunctionCall) sobek.Value {
		id := call.Argument(0).String()
		name(id, "the action's id")
		return remover(add(pl, &h.actions, &TrackAction{Plugin: pl.id, ID: pl.id + "." + id, Label: call.Argument(1).String(),
			pl: pl, run: function(call.Argument(2), "the action's run")}))
	})
	set("registerCommand", func(call sobek.FunctionCall) sobek.Value {
		id := call.Argument(0).String()
		name(id, "the command's id")
		return remover(add(pl, &h.commands, &Command{Plugin: pl.id, ID: pl.id + "." + id, Title: call.Argument(1).String(),
			Shortcut: call.Argument(2).String(), pl: pl, run: function(call.Argument(3), "the command's run")}))
	})

	// Source callbacks receive data, never file handles or account secrets.
	set("registerProvider", func(call sobek.FunctionCall) sobek.Value {
		pl.requirePermission("sources.provider")
		id := call.Argument(0).String()
		if pl.hasPermission("network") {
			panic(vm.NewTypeError("source providers cannot request network access"))
		}
		if pl.id != id || pl.source != id {
			panic(vm.NewTypeError("provider must match plugin and source IDs"))
		}
		remove, err := pl.registerProvider(id, function(call.Argument(1), "provider callback"))
		if err != nil {
			panic(vm.NewTypeError(err.Error()))
		}
		return remover(remove)
	})

	// Plugin music sources: registered only with the plugin's declared
	// network and playback permissions, through the main program's bridge.
	set("registerSource", func(call sobek.FunctionCall) sobek.Value {
		id := call.Argument(0).String()
		name := call.Argument(1).String()
		var hosts []string
		pl.toGo(call.Argument(2), &hosts)
		selectQuality := call.Argument(3).ToBoolean()
		search := function(call.Argument(4), "the source's search")
		resolve := function(call.Argument(5), "the source's resolve")
		var lyrics jsFunc
		if v := call.Argument(6); v != nil && !sobek.IsUndefined(v) && !sobek.IsNull(v) {
			lyrics = function(v, "the source's lyrics")
		}
		optional := func(index int, what string) jsFunc {
			v := call.Argument(index)
			if v == nil || sobek.IsUndefined(v) || sobek.IsNull(v) {
				return nil
			}
			return function(v, what)
		}
		album := optional(7, "the source's album")
		artist := optional(8, "the source's artist")
		playlist := optional(9, "the source's playlist")
		radio := optional(10, "the source's radio")
		suggestions := optional(11, "the source's suggestions")
		opts := pluginsources.Options{SelectQuality: selectQuality}
		if comments := optional(25, "comments"); comments != nil {
			opts.Comments = func(ctx context.Context, id, cursor string) (_ pluginsources.CommentPage, err error) {
				defer pl.measure("comments")(&err)
				page, err := sourceJSON[pluginsources.CommentPage](pl, ctx, comments, id, pageOptions(pluginsources.MaxComments, cursor))
				if err == nil && page.Items == nil {
					err = fmt.Errorf("missing comment items")
				}
				if err == nil {
					err = pluginsources.CheckCursor(page.NextCursor)
				}
				return page, err
			}
		}
		if status := optional(12, "auth.status"); status != nil {
			opts.Auth.Status = func(ctx context.Context) (_ pluginsources.AccountStatus, err error) {
				defer pl.measure("auth.status")(&err)
				// Older sources may return non-string IDs. Keep their profile usable
				// without treating a rounded number as a stable identity.
				result, err := sourceJSON[struct {
					pluginsources.AccountStatus
					ID json.RawMessage `json:"id"`
				}](pl, ctx, status)
				_ = json.Unmarshal(result.ID, &result.AccountStatus.ID)
				return result.AccountStatus, err
			}
		}
		if signOut := optional(13, "auth.signOut"); signOut != nil {
			opts.Auth.SignOut = func(ctx context.Context) (err error) {
				defer pl.measure("auth.signOut")(&err)
				_, err = pl.callJSON(ctx, signOut)
				return err
			}
		}
		if start := optional(14, "auth.qr.start"); start != nil {
			opts.Auth.Start = func(ctx context.Context) (_ pluginsources.QRChallenge, err error) {
				defer pl.measure("auth.qr.start")(&err)
				return sourceJSON[pluginsources.QRChallenge](pl, ctx, start)
			}
		}
		if poll := optional(15, "auth.qr.poll"); poll != nil {
			opts.Auth.Poll = func(ctx context.Context, key string) (_ pluginsources.QRResult, err error) {
				defer pl.measure("auth.qr.poll")(&err)
				return sourceJSON[pluginsources.QRResult](pl, ctx, poll, key)
			}
		}
		if lists := optional(16, "library.playlists"); lists != nil {
			opts.Playlists = func(ctx context.Context) (_ []media.Playlist, err error) {
				defer pl.measure("library.playlists")(&err)
				return sourceJSON[[]media.Playlist](pl, ctx, lists)
			}
		}
		if liked := optional(17, "library.liked"); liked != nil {
			opts.Liked = func(ctx context.Context) (_ []media.Track, err error) {
				defer pl.measure("library.liked")(&err)
				return sourceJSON[[]media.Track](pl, ctx, liked)
			}
		}
		if read := optional(27, "playlistPage"); read != nil {
			opts.PlaylistPage = func(ctx context.Context, id, cursor string) (_ pluginsources.PlaylistPage, err error) {
				defer pl.measure("playlistPage")(&err)
				page, err := sourceJSON[pluginsources.PlaylistPage](pl, ctx, read, id, pageOptions(pluginsources.MaxPlaylistPage, cursor))
				if err == nil {
					err = page.Validate(id, cursor)
				}
				return page, err
			}
		}
		if read := optional(26, "library.likedPage"); read != nil {
			opts.LikedPage = func(ctx context.Context, cursor string) (_ pluginsources.LikedPage, err error) {
				defer pl.measure("library.likedPage")(&err)
				page, err := sourceJSON[pluginsources.LikedPage](pl, ctx, read, pageOptions(pluginsources.MaxLikedPage, cursor))
				if err == nil {
					err = page.Validate()
				}
				return page, err
			}
		}
		if write := optional(24, "library.setLiked"); write != nil {
			pl.requirePermission("library.likes.write")
			opts.SetLiked = func(ctx context.Context, id string, liked bool, account string) (err error) {
				defer pl.measure("library.setLiked")(&err)
				_, err = pl.callJSON(ctx, write, id, liked, account)
				return err
			}
		}
		if tags := optional(18, "roamTags"); tags != nil {
			opts.RoamTags = func(ctx context.Context) (_ []string, err error) {
				defer pl.measure("roamTags")(&err)
				return sourceJSON[[]string](pl, ctx, tags)
			}
		}
		if roam := optional(19, "roam"); roam != nil {
			opts.Roam = func(ctx context.Context, tag string) (_ []media.Track, err error) {
				defer pl.measure("roam")(&err)
				out, err := pl.callJSON(ctx, roam, tag)
				if err != nil {
					return nil, err
				}
				return decodeTracks("roam", out)
			}
		}
		if home := optional(20, "home"); home != nil {
			opts.Home = func(ctx context.Context) (_ []pluginsources.HomeShelf, err error) {
				defer pl.measure("home")(&err)
				return sourceJSON[[]pluginsources.HomeShelf](pl, ctx, home)
			}
		}
		if check := optional(23, "availabilityBatch"); check != nil {
			opts.AvailabilityBatch = func(ctx context.Context, ids []string) (_ []pluginsources.Availability, err error) {
				defer pl.measure("availabilityBatch")(&err)
				return sourceJSON[[]pluginsources.Availability](pl, ctx, check, ids)
			}
		}
		if batch := optional(22, "metadataBatch"); batch != nil {
			opts.MetadataBatch = func(ctx context.Context, ids []string) (_ []pluginsources.Metadata, err error) {
				defer pl.measure("metadataBatch")(&err)
				return sourceJSON[[]pluginsources.Metadata](pl, ctx, batch, ids)
			}
		} else if single := optional(21, "metadata"); single != nil {
			opts.Metadata = func(ctx context.Context, id string) (_ pluginsources.Metadata, err error) {
				defer pl.measure("metadata")(&err)
				return sourceJSON[pluginsources.Metadata](pl, ctx, single, id)
			}
		}
		remove, err := pl.registerSource(id, name, hosts, opts, search, resolve, lyrics, album, artist, playlist, radio, suggestions)
		if err != nil {
			panic(vm.NewTypeError(err.Error()))
		}
		return remover(remove)
	})
	set("sourcesSearch", func(id, query string) sobek.Value {
		if pl.inSourceCallback() {
			err := fmt.Errorf("api.sources.search: a plugin source callback cannot search plugin sources")
			return pl.async(func(context.Context) (any, error) { return nil, err })
		}
		return pl.async(func(ctx context.Context) (any, error) {
			return env.PluginSources().Search(ctx, media.PluginSource(pl.id, id), query)
		})
	})

	// Settings, storage and the desktop.
	set("settings", func() sobek.Value {
		// The volume the player's state gives, not the number
		// settings.json keeps.
		st := env.Preferences()
		st.Volume = volume.Of(st.Volume)
		v, err := pl.freeze(sobek.Undefined(), pl.fromGo(st))
		if err != nil {
			panic(err)
		}
		return v
	})
	set("storageGet", func(key string) sobek.Value {
		pl.requirePermission("storage")
		return pl.async(func(context.Context) (any, error) {
			values, err := env.Storage(pl.id)
			if v, ok := values[key]; ok && err == nil {
				return v, nil
			}
			return none{}, err
		})
	})
	set("storageSet", func(key, value string) sobek.Value {
		pl.requirePermission("storage")
		return pl.async(func(context.Context) (any, error) { return none{}, env.StorageSet(pl.id, key, value) })
	})
	set("storageDelete", func(key string) sobek.Value {
		pl.requirePermission("storage")
		return pl.async(func(context.Context) (any, error) { return none{}, env.StorageDelete(pl.id, key) })
	})
	set("notify", func(title, body string) sobek.Value {
		pl.requirePermission("notifications")
		return pl.async(func(context.Context) (any, error) { return none{}, env.Notify(title, body) })
	})
	set("openExternal", func(url string) sobek.Value {
		return pl.async(func(context.Context) (any, error) { return none{}, env.OpenExternal(url) })
	})

	// The cryptographic primitives for request signing. They are generic
	// operations: no service's protocol lives here.
	set("cryptoMd5", pl.cryptoMD5)
	set("cryptoSha256", pl.cryptoSHA256)
	set("cryptoRandomBytes", pl.cryptoRandomBytes)
	set("cryptoAesEncrypt", func(call sobek.FunctionCall) sobek.Value { return pl.cryptoAES(call, false) })
	set("cryptoAesDecrypt", func(call sobek.FunctionCall) sobek.Value { return pl.cryptoAES(call, true) })
	set("cryptoModPow", pl.cryptoModPow)
	set("cryptoRsaEncryptNoPadding", pl.cryptoRSANoPadding)
	return n
}

// themeJSON is the look plugins draw in, as api.ui.theme gives it.
func themeJSON(t Theme) map[string]any {
	return map[string]any{
		"accent": t.Accent, "accentText": t.AccentText, "text": t.Text, "muted": t.Muted,
		"background": t.Background, "surface": t.Surface, "tiles": t.Tiles, "tileText": t.TileText, "dark": t.Dark,
	}
}

// analyserObject is the analyser of MixMusic's own player, for
// visualizers: an object with the reading methods and properties of Web
// Audio's AnalyserNode, of fftSize 256.
func (pl *plugin) analyserObject() sobek.Value {
	if pl.analyser != nil {
		return pl.analyser
	}
	vm := pl.vm
	env := pl.h.env
	o := vm.NewObject()
	o.Set("fftSize", 256)
	o.Set("frequencyBinCount", 128)
	o.Set("minDecibels", -100)
	o.Set("maxDecibels", -30)
	o.Set("smoothingTimeConstant", 0.8)
	o.Set("getByteFrequencyData", func(v sobek.Value) {
		if b, ok := v.Export().([]byte); ok {
			for i, x := range env.NativeAnalyser(false, false).Bytes {
				if i >= len(b) {
					break
				}
				b[i] = byte(x)
			}
		}
	})
	o.Set("getFloatFrequencyData", func(v sobek.Value) {
		if f, ok := v.Export().([]float32); ok {
			for i, x := range env.NativeAnalyser(true, false).Decibels {
				if i >= len(f) {
					break
				}
				f[i] = float32(x)
			}
		}
	})
	o.Set("getByteTimeDomainData", func(v sobek.Value) {
		if b, ok := v.Export().([]byte); ok {
			for i, x := range env.NativeAnalyser(false, true).Waveform {
				if i >= len(b) {
					break
				}
				b[i] = byte(min(max(128*(1+x), 0), 255))
			}
		}
	})
	o.Set("getFloatTimeDomainData", func(v sobek.Value) {
		if f, ok := v.Export().([]float32); ok {
			for i, x := range env.NativeAnalyser(false, true).Waveform {
				if i >= len(f) {
					break
				}
				f[i] = float32(x)
			}
		}
	})
	pl.analyser = o
	return o
}
