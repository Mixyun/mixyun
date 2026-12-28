package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/tags"
)

type nasRecord struct {
	Version        string
	ArtworkChecked bool
	MetadataRead   bool
	FolderCover    *NASEntry `json:",omitempty"`
	Track          media.Track
}

type NASLibrary struct {
	NeedsArtworkScan bool
	Account          NASAccount
	Tracks           []media.Track
	text             []string
	byID             map[string]int
}

func nasLibrary(account NASAccount, records []nasRecord) *NASLibrary {
	tracks := make([]media.Track, len(records))
	needsScan := false
	for position, record := range records {
		needsScan = needsScan || !record.ArtworkChecked
		tracks[position] = record.Track
	}
	index := NewNASLibrary(account, tracks)
	index.NeedsArtworkScan = needsScan
	return index
}

func NewNASLibrary(account NASAccount, tracks []media.Track) *NASLibrary {
	index := &NASLibrary{Account: account, byID: make(map[string]int, len(tracks))}
	for _, track := range tracks {
		if _, exists := index.byID[track.ID]; exists {
			continue
		}
		index.byID[track.ID] = len(index.Tracks)
		index.Tracks = append(index.Tracks, track)
		index.text = append(index.text, localfiles.TrackSearchText(track))
	}
	return index
}

func (accounts *Accounts) SearchNAS(index *NASLibrary, query string) []media.Track {
	out, _ := (catalog.ProviderSearch{Registry: accounts.a.PluginSources()}).Index(context.Background(), media.NASSetting, query, len(index.Tracks), func(q string, limit int) media.SearchResults {
		tracks := index.Search(q)
		return media.SearchResults{Tracks: tracks[:min(len(tracks), limit)]}
	})
	return out.Tracks
}

func (index *NASLibrary) Search(query string) []media.Track {
	matches := localfiles.TrackFilter(query)
	var results []media.Track
	for position, text := range index.text {
		if matches(text) {
			results = append(results, index.Tracks[position])
		}
	}
	return results
}

func (index *NASLibrary) Track(directory, name string) media.Track {
	track := index.Account.Track(directory, name)
	if position, ok := index.byID[track.ID]; ok {
		return index.Tracks[position]
	}
	return track
}

func (accounts *Accounts) nasCache(account NASAccount) (*store.File[[]nasRecord], error) {
	return store.Open(filepath.Join(accounts.a.opts.CacheDir, "nas", account.key()+".json"), []nasRecord{})
}

func (accounts *Accounts) NASLibrary(ctx context.Context) (*NASLibrary, error) {
	account, err := accounts.NASAccount(ctx)
	if err != nil || account.Folder == "" {
		return nil, err
	}
	cache, err := accounts.nasCache(account)
	if err != nil {
		return nil, err
	}
	return nasLibrary(account, cache.Get()), nil
}

func (accounts *Accounts) ScanNAS(ctx context.Context, account NASAccount) (*NASLibrary, error) {
	application := accounts.a
	application.nasScanMu.Lock()
	defer application.nasScanMu.Unlock()
	application.nasMu.Lock()
	if application.nasSession == nil {
		application.nasSession, application.nasStop = context.WithCancel(context.Background())
	}
	session := application.nasSession
	login, err := application.nasStore.Load()
	application.nasMu.Unlock()
	if err != nil || login.Folder != account.Folder || login.Username != account.Username {
		return nil, ErrNASAccess
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	detach := context.AfterFunc(session, cancel)
	defer detach()
	cache, err := accounts.nasCache(account)
	if err != nil {
		return nil, err
	}
	previous := make(map[string]nasRecord)
	for _, record := range cache.Get() {
		// Revisit pre-artwork indexes and any covers evicted from the cache.
		if !record.ArtworkChecked {
			continue
		}
		if len(record.Track.Artwork) > 0 && application.localFiles != nil {
			file, ok := application.localFiles.ArtFile(record.Track.Artwork[0].URL)
			if !ok {
				continue
			}
			if _, err := os.Stat(file); err != nil {
				continue
			}
		}
		previous[record.Track.ID] = record
	}
	var records []nasRecord
	directories := []string{""}
	for position := 0; position < len(directories); position++ {
		directory := directories[position]
		if strings.Count(directory, "/") > 128 {
			return nil, ErrNASListing
		}
		var cover NASEntry
		entries, err := accounts.browseNAS(ctx, login, directory, &cover)
		if err != nil {
			return nil, err
		}
		var coverURL string
		var triedCover bool
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if entry.Directory {
				directories = append(directories, path.Join(directory, entry.Name))
				continue
			}
			track := account.Track(directory, entry.Name)
			record, ok := previous[track.ID]
			if !ok || !record.MetadataRead || entry.Version == "" || record.Version != entry.Version {
				if err := application.readNASMetadata(ctx, session, login, &track); err != nil {
					return nil, err
				}
				record = nasRecord{Version: entry.Version, Track: track, MetadataRead: true, ArtworkChecked: true}
			}
			// A folder image can change independently of the audio file.
			if record.FolderCover != nil {
				if cover.Version != "" && *record.FolderCover == cover && len(record.Track.Artwork) > 0 {
					coverURL = record.Track.Artwork[0].URL
					triedCover = true
				}
				record.Track.Artwork = nil
				record.FolderCover = nil
			}
			if len(record.Track.Artwork) == 0 && cover.Name != "" && application.localFiles != nil {
				if !triedCover {
					coverURL = application.nasFolderCover(ctx, login, directory, cover.Name)
					triedCover = true
				}
				if coverURL != "" {
					record.Track.Artwork = []media.Image{{URL: coverURL}}
					record.FolderCover = &cover
				}
			}
			records = append(records, record)
		}
	}
	application.nasMu.Lock()
	defer application.nasMu.Unlock()
	if session.Err() != nil || ctx.Err() != nil {
		return nil, context.Canceled
	}
	if err := cache.Set(records); err != nil {
		return nil, err
	}
	return nasLibrary(account, records), nil
}

func (application *App) readNASMetadata(ctx, session context.Context, login nasCredential, track *media.Track) error {
	request, _, err := nasRequestForFile(login, track.ID)
	if err != nil {
		return err
	}
	source, err := application.openNASRequest(ctx, session, request, nil)
	if err != nil {
		return err
	}
	defer source.Close()
	duration, probeErr := audio.Probe(source)
	if errors.Is(probeErr, ErrNASListing) || errors.Is(probeErr, ErrNASAccess) || errors.Is(probeErr, errNASRange) {
		return probeErr
	}
	if probeErr == nil {
		track.DurationMs = int(duration / time.Millisecond)
	}
	metadata, err := tags.Read(source)
	if errors.Is(err, ErrNASListing) || errors.Is(err, ErrNASAccess) || errors.Is(err, errNASRange) {
		return err
	}
	if picture := metadata.Picture; picture != nil && application.localFiles != nil {
		if url, ok := application.localFiles.KeepCover(picture.Data, picture.MIME); ok {
			track.Artwork = []media.Image{{URL: url}}
		}
	}
	if metadata.Title != "" {
		track.Title = metadata.Title
	}
	for _, artist := range metadata.Artists {
		track.Artists = append(track.Artists, media.Ref{Name: artist})
	}
	if metadata.Album != "" {
		track.Album = &media.Ref{Name: metadata.Album}
	}
	track.Explicit = metadata.Explicit
	track.ISRC = metadata.ISRC
	track.Genre, track.ReleaseYear = metadata.Genre, metadata.Year
	return ctx.Err()
}

// An unreadable optional image must not prevent indexing playable tracks.
func (a *App) nasFolderCover(ctx context.Context, login nasCredential, directory, name string) string {
	root, err := nasURL(login, directory)
	if err != nil || !validNASPath(name) {
		return ""
	}
	root.Path += name
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, root.String(), nil)
	if err != nil {
		return ""
	}
	req.SetBasicAuth(login.Username, login.Password)
	client := nasClient(a.nasTransport, root, login.Fingerprint)
	if privateNAS(root) {
		defer client.CloseIdleConnections()
	}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > localfiles.MaxCoverBytes {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, localfiles.MaxCoverBytes+1))
	if err != nil || len(data) > localfiles.MaxCoverBytes {
		return ""
	}
	url, ok := a.localFiles.KeepCover(data, http.DetectContentType(data))
	if !ok {
		return ""
	}
	return url
}
