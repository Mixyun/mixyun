package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/bilibili"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/store"
)

// A local marker lets the library show a saved account without opening the
// keychain at launch. The session is loaded only for authenticated requests.
type biliAccount struct {
	mu         sync.Mutex
	secret     jsonSecret[bilibili.Session]
	marker     string
	saved      atomic.Bool
	session    bilibili.Session
	generation uint64
}

func (b *biliAccount) init(dir string, keep ...keeper) {
	s := newSecretStore(dir, "bilibili-session", "", "bilibili-session.dpapi")
	if len(keep) > 0 && keep[0] != nil {
		s.keep = keep[0]
	}
	b.secret = jsonSecret[bilibili.Session]{s}
	b.marker = filepath.Join(dir, "bilibili-connected")
	_, err := os.Stat(b.marker)
	b.saved.Store(err == nil)
}

func (b *biliAccount) connected() bool {
	return b.saved.Load()
}

func (b *biliAccount) load() (bilibili.Session, uint64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.connected() {
		return bilibili.Session{}, 0, bilibili.ErrSignedOut
	}
	if b.session.Cookie == "" {
		session, err := b.secret.Load()
		if errors.Is(err, mygo.ErrSecretNotFound) {
			b.saved.Store(false)
			b.generation++
			_ = os.Remove(b.marker)
			return bilibili.Session{}, 0, bilibili.ErrSignedOut
		}
		if err != nil {
			return bilibili.Session{}, 0, err
		}
		b.session = session
	}
	return b.session, b.generation, nil
}

func (b *biliAccount) clear() error {
	if err := b.secret.Clear(); err != nil {
		return err
	}
	b.session = bilibili.Session{}
	b.saved.Store(false)
	b.generation++
	if err := os.Remove(b.marker); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (b *biliAccount) finish(generation uint64, err error) error {
	b.mu.Lock()
	if generation != b.generation {
		b.mu.Unlock()
		return context.Canceled
	}
	if errors.Is(err, bilibili.ErrSignedOut) {
		clearErr := b.clear()
		b.mu.Unlock()
		if clearErr != nil {
			return clearErr
		}
		notify()
	} else {
		b.mu.Unlock()
	}
	return err
}

func (s *Accounts) BilibiliLogout(ctx context.Context) error {
	b := &s.a.bili
	b.mu.Lock()
	err := b.clear()
	b.mu.Unlock()
	notify()
	return err
}

type BilibiliQR struct {
	Matrix     [][]bool
	key        string
	generation uint64
}

func (s *Accounts) BilibiliQR(ctx context.Context) (BilibiliQR, error) {
	b := &s.a.bili
	b.mu.Lock()
	b.generation++
	gen := b.generation
	b.mu.Unlock()
	qr, err := bilibili.NewChallenge(ctx)
	if err != nil {
		return BilibiliQR{}, err
	}
	matrix, err := netease.QRMatrix(qr.URL)
	return BilibiliQR{Matrix: matrix, key: qr.Key, generation: gen}, err
}

func (s *Accounts) BilibiliCheck(ctx context.Context, qr BilibiliQR) (bilibili.QRStatus, error) {
	status, session, err := bilibili.Poll(ctx, qr.key)
	if err != nil || status != bilibili.Confirmed {
		return status, err
	}
	if !s.a.settings.Get().SourceOn(settings.SourceBilibili) {
		return status, context.Canceled
	}
	err = s.a.bili.commit(ctx, qr.generation, session)
	if err == nil {
		notify()
	}
	return status, err
}

func (b *biliAccount) commit(ctx context.Context, generation uint64, session bilibili.Session) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if generation != b.generation || b.connected() || ctx.Err() != nil {
		return context.Canceled
	}
	if err := b.secret.Save(session); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return errors.Join(err, b.secret.Clear())
	}
	if err := store.WriteFile(b.marker, []byte("1")); err != nil {
		return errors.Join(err, b.secret.Clear())
	}
	b.session = session
	b.saved.Store(true)
	b.generation++
	return nil
}

func (a *App) biliSession() (bilibili.Session, uint64, error) {
	if !a.settings.Get().SourceOn(settings.SourceBilibili) {
		return bilibili.Session{}, 0, context.Canceled
	}
	wasConnected := a.bili.connected()
	session, generation, err := a.bili.load()
	if wasConnected && errors.Is(err, bilibili.ErrSignedOut) {
		notify()
	}
	return session, generation, err
}

func (c *Collection) BilibiliFavorites(ctx context.Context) ([]media.Playlist, error) {
	session, gen, err := c.a.biliSession()
	if err != nil {
		return nil, err
	}
	folders, err := session.Favorites(ctx)
	if err = c.a.bili.finish(gen, err); err != nil {
		return nil, err
	}
	return folders, nil
}

func (a *App) biliPage(ctx context.Context, id string, page int) (media.Playlist, error) {
	session, gen, err := a.biliSession()
	if err != nil {
		return media.Playlist{}, err
	}
	p, err := session.FavoritePage(ctx, id, page)
	if err = a.bili.finish(gen, err); err != nil {
		return media.Playlist{}, err
	}
	return p, nil
}

func (a *App) biliReader(p media.Playlist) media.CountedPageFunc {
	_, id, _ := media.ParseID(p.ID)
	seen := map[string]bool{}
	for _, t := range p.Tracks {
		seen[t.ID] = true
	}
	return func(ctx context.Context, token string) ([]media.Track, string, media.Unplayable, error) {
		n, err := strconv.Atoi(token)
		if err != nil || n < 2 || n > media.MaxTracks {
			return nil, "", media.Unplayable{}, media.ErrBadID
		}
		next, err := a.biliPage(ctx, id, n)
		if err != nil {
			return nil, "", media.Unplayable{}, err
		}
		var tracks []media.Track
		for _, t := range next.Tracks {
			if !seen[t.ID] {
				tracks = append(tracks, t)
				seen[t.ID] = true
			}
		}
		return tracks, next.More, media.Unplayable{}, nil
	}
}
