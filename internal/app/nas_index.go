package app

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/tags"
)

type nasRecord struct {
	Version        string
	ArtworkChecked bool
	Track          media.Track
}

type NASLibrary struct {
	Account NASAccount
	Tracks  []media.Track
	text    []string
	byID    map[string]int
}

func nasLibrary(account NASAccount, records []nasRecord) *NASLibrary {
	tracks := make([]media.Track, len(records))
	for position, record := range records {
		tracks[position] = record.Track
	}
	return NewNASLibrary(account, tracks)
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
		entries, err := listNAS(ctx, application.nasTransport, login, directory)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if entry.Directory {
				directories = append(directories, path.Join(directory, entry.Name))
				continue
			}
			track := account.Track(directory, entry.Name)
			if cached, ok := previous[track.ID]; ok && entry.Version != "" && cached.Version == entry.Version {
				records = append(records, cached)
				continue
			}
			if err := application.readNASMetadata(ctx, session, login, &track); err != nil {
				return nil, err
			}
			records = append(records, nasRecord{Version: entry.Version, Track: track, ArtworkChecked: true})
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
	return ctx.Err()
}
