package catalog

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/subsonic"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// ProviderSearch passes only catalog data to the plugin. OAuth, cookies,
// server addresses and library access checks never cross the JS boundary.
type ProviderSearch struct{ Registry *pluginsources.Registry }

func (p ProviderSearch) results(ctx context.Context, key string, src media.Source, page any) (media.SearchResults, error) {
	return p.decode(ctx, key, src, "results", page)
}

func (p ProviderSearch) decode(ctx context.Context, key string, src media.Source, method string, page any) (media.SearchResults, error) {
	var out media.SearchResults
	if err := p.Registry.CallProvider(ctx, key, method, page, &out); err != nil {
		return EmptyResults(), err
	}
	valid := func(id string, source media.Source) bool {
		parsed, _, err := media.ParseID(id)
		return err == nil && parsed == src && source == src
	}
	for _, tracks := range [][]media.Track{out.Tracks, out.Videos} {
		for _, t := range tracks {
			if !valid(t.ID, t.Source) {
				return EmptyResults(), media.ErrBadID
			}
		}
	}
	for _, a := range out.Albums {
		if !valid(a.ID, a.Source) {
			return EmptyResults(), media.ErrBadID
		}
		for _, t := range a.Tracks {
			if !valid(t.ID, t.Source) {
				return EmptyResults(), media.ErrBadID
			}
		}
	}
	for _, a := range out.Artists {
		if !valid(a.ID, a.Source) {
			return EmptyResults(), media.ErrBadID
		}
	}
	for _, a := range out.Playlists {
		if !valid(a.ID, a.Source) {
			return EmptyResults(), media.ErrBadID
		}
	}
	return out, nil
}

func (p ProviderSearch) Music(client *youtube.Client) SearchFunc {
	return func(ctx context.Context, q string) (media.SearchResults, error) {
		var plan struct {
			Query   string
			Filters map[string]string
		}
		if err := p.Registry.CallProvider(ctx, settings.SourceYouTubeMusic, "search", q, &plan); err != nil {
			return EmptyResults(), err
		}
		if len(plan.Filters) == 0 || len(plan.Filters) > 8 {
			return EmptyResults(), errors.New("invalid music filters")
		}
		pages := make(map[string][]media.Item)
		var mu sync.Mutex
		var wg sync.WaitGroup
		var failures []error
		for name, params := range plan.Filters {
			wg.Go(func() {
				items, err := client.SearchShelf(ctx, plan.Query, params)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					failures = append(failures, err)
					return
				}
				pages[name] = items
			})
		}
		wg.Wait()
		if len(pages) == 0 {
			return EmptyResults(), errors.Join(failures...)
		}
		return p.results(ctx, settings.SourceYouTubeMusic, media.SourceYouTube, pages)
	}
}

func (p ProviderSearch) Videos(ctx context.Context, client *youtube.Client, q string) (media.SearchResults, error) {
	var plan struct{ Query string }
	if err := p.Registry.CallProvider(ctx, settings.SourceYouTube, "search", q, &plan); err != nil {
		return EmptyResults(), err
	}
	page, err := client.WebSections(ctx, plan.Query)
	if err != nil {
		return EmptyResults(), err
	}
	return p.results(ctx, settings.SourceYouTube, media.SourceYouTube, page)
}

func (p ProviderSearch) Spotify(client *spotify.Client, user func(context.Context) string) SearchFunc {

	return func(ctx context.Context, q string) (media.SearchResults, error) {
		var plan struct {
			Q, Type string
			Limit   int
		}
		if err := p.Registry.CallProvider(ctx, settings.SourceSpotify, "search", q, &plan); err != nil {
			return EmptyResults(), err
		}
		page, err := client.SearchPage(ctx, plan.Q, plan.Type, plan.Limit)
		if err != nil {
			return EmptyResults(), err
		}
		return p.results(ctx, settings.SourceSpotify, media.SourceSpotify, map[string]any{"page": page, "user": user(ctx)})
	}
}

func (p ProviderSearch) Navidrome(client *subsonic.Client) SearchFunc {
	return func(ctx context.Context, q string) (media.SearchResults, error) {
		var plan struct {
			Query                              string
			SongCount, AlbumCount, ArtistCount int
		}
		if err := p.Registry.CallProvider(ctx, settings.SourceNavidrome, "search", q, &plan); err != nil {
			return EmptyResults(), err
		}
		page, err := client.SearchPage(ctx, plan.Query, plan.SongCount, plan.AlbumCount, plan.ArtistCount)
		if err != nil {
			return EmptyResults(), err
		}
		return p.results(ctx, settings.SourceNavidrome, media.SourceNavidrome, page)
	}
}

func (p ProviderSearch) Jellyfin(ctx context.Context, q string, request func(string, int, int) (any, error)) (media.SearchResults, error) {
	var plan struct {
		SearchTerm    string
		Limit, Offset int
	}
	if err := p.Registry.CallProvider(ctx, settings.SourceJellyfin, "search", q, &plan); err != nil {
		return EmptyResults(), err
	}
	page, err := request(plan.SearchTerm, min(100, max(1, plan.Limit)), max(0, plan.Offset))
	if err != nil {
		return EmptyResults(), err
	}
	return p.results(ctx, settings.SourceJellyfin, media.SourceJellyfin, page)
}

// Index lets the plugin select query terms and result kinds while the
// host's index keeps paths and unrequested records private.
func (p ProviderSearch) Index(ctx context.Context, key, q string, limit int, search func(string, int) media.SearchResults) (media.SearchResults, error) {
	if !p.Registry.Managed() {
		return search(q, limit), nil
	}
	var plan struct {
		Query string
		Limit int
		Kinds []string
	}
	if err := p.Registry.CallProvider(ctx, key, "search", map[string]any{"query": q, "limit": limit}, &plan); err != nil {
		return EmptyResults(), err
	}
	out := search(plan.Query, min(limit, max(0, plan.Limit)))
	if !slices.Contains(plan.Kinds, "tracks") {
		out.Tracks = nil
	}
	if !slices.Contains(plan.Kinds, "albums") {
		out.Albums = nil
	}
	if !slices.Contains(plan.Kinds, "artists") {
		out.Artists = nil
	}
	return out, nil
}

// NavidromeLibrary binds requests to the selected ID and the signed-in server.
func (p ProviderSearch) NavidromeLibrary(ctx context.Context, client *subsonic.Client, kind, id string) (media.SearchResults, error) {
	var plan struct {
		Method, Type string
		Size         int
	}
	if err := p.Registry.CallProvider(ctx, settings.SourceNavidrome, "browse", map[string]string{"kind": kind}, &plan); err != nil {
		return EmptyResults(), err
	}
	page, err := client.LibraryPage(ctx, plan.Method, id, plan.Type, plan.Size)
	if err != nil {
		return EmptyResults(), err
	}
	return p.decode(ctx, settings.SourceNavidrome, media.SourceNavidrome, "library", page)
}

func (p ProviderSearch) NavidromeAlbum(ctx context.Context, client *subsonic.Client, id string) (media.Album, error) {
	out, err := p.NavidromeLibrary(ctx, client, "album", id)
	if err != nil {
		return media.Album{}, err
	}
	if len(out.Albums) != 1 || out.Albums[0].ID != media.ID(media.SourceNavidrome, id) {
		return media.Album{}, media.ErrBadID
	}
	return out.Albums[0], nil
}

func (p ProviderSearch) NavidromeArtist(ctx context.Context, client *subsonic.Client, id string) (media.Artist, error) {
	out, err := p.NavidromeLibrary(ctx, client, "artist", id)
	if err != nil {
		return media.Artist{}, err
	}
	if len(out.Artists) != 1 || out.Artists[0].ID != media.ID(media.SourceNavidrome, id) {
		return media.Artist{}, media.ErrBadID
	}
	return out.Artists[0], nil
}

func (p ProviderSearch) JellyfinLimit(ctx context.Context, kind string, limit int) (int, error) {
	if !p.Registry.Managed() {
		return limit, nil
	}
	var plan struct{ Limit int }
	if err := p.Registry.CallProvider(ctx, settings.SourceJellyfin, "browse", map[string]any{"kind": kind, "limit": limit}, &plan); err != nil {
		return 0, err
	}
	return min(max(1, plan.Limit), 100), nil
}
