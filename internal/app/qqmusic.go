package app

import (
	"context"
	"errors"

	"github.com/fzn0x/mixmusic/internal/core/engine"
	"github.com/fzn0x/mixmusic/internal/qqmusic"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// qqMusicSecret is the key of the QQ Music session in the system's
// credential store.
const qqMusicSecret = "qqmusic-session"

// QQMusicAccount is the state of the QQ Music account: whether a session is
// kept, and the highest quality its entitlement allows.
type QQMusicAccount struct {
	SignedIn bool          `json:"signedIn"`
	UIN      string        `json:"uin,omitempty"`
	VIP      bool          `json:"vip,omitempty"`
	Level    qqmusic.Level `json:"level,omitempty"`
	Expired  bool          `json:"expired,omitempty"`
}

// QQMusicQR is a QQ Music QR login challenge for platforms that show a QR
// code themselves.
type QQMusicQR struct {
	Key   string
	URL   string
	Image []byte
}

// openQQMusic loads the QQ Music session kept between runs and wires the
// stream resolver to ask QQ Music as that account.
func (a *App) openQQMusic() {
	if s, err := a.qqSessionStore.Load(); err == nil && s.SignedIn() {
		a.qq.SetSession(s)
	}
	a.resolver.QQMusic = a.qqmusicStream
}

func (a *App) qqMusicAccount() QQMusicAccount {
	s := a.qq.Session()
	a.qqMu.Lock()
	expired, expiredUIN := a.qqExpired, a.qqExpiredUIN
	a.qqMu.Unlock()
	if !s.SignedIn() {
		return QQMusicAccount{
			UIN:     expiredUIN,
			Level:   qqmusic.LevelStandard,
			Expired: expired,
		}
	}
	ent := s.Entitlement()
	return QQMusicAccount{
		SignedIn: true,
		UIN:      s.UIN,
		VIP:      ent.VIP,
		Level:    ent.MaxLevel,
		Expired:  expired,
	}
}

func (a *App) qqGeneration() uint64 {
	a.qqMu.Lock()
	defer a.qqMu.Unlock()
	return a.qqGen
}

func (a *App) expireQQMusic(gen uint64, uin string) {
	a.qqMu.Lock()
	if a.qqGen != gen {
		a.qqMu.Unlock()
		return
	}
	a.qqGen++
	a.qqExpired = true
	a.qqExpiredUIN = uin
	a.qqMu.Unlock()
	a.qq.SetSession(qqmusic.Session{})
	_ = a.qqSessionStore.Clear()
	notify()
}

// qqmusicStream finds the audio of a QQ Music song in quality, as the
// resolver asks.
func (a *App) qqmusicStream(ctx context.Context, mid string, quality stream.Quality) (stream.Stream, error) {
	gen := a.qqGeneration()
	sess := a.qq.Session()
	st, err := engine.ResolveQQMusicStream(ctx, a.qq, mid, engine.QQMusicLevel(quality))
	if errors.Is(err, qqmusic.ErrSignedOut) && sess.SignedIn() {
		a.expireQQMusic(gen, sess.UIN)
	}
	return st, err
}

// QQMusicQR creates a QR login challenge for QQ Music.
func (s *Accounts) QQMusicQR(ctx context.Context) (QQMusicQR, error) {
	ch, err := s.a.qq.QRKey(ctx)
	if err != nil {
		return QQMusicQR{}, err
	}
	return QQMusicQR{Key: ch.Key, URL: ch.URL, Image: ch.Image}, nil
}

// QQMusicQRCheck polls key once and keeps the session QQ Music returns once
// the user confirmed the sign-in.
func (s *Accounts) QQMusicQRCheck(ctx context.Context, key string) (qqmusic.QRStatus, AccountsStatus, error) {
	st, session, err := s.a.qq.QRCheck(ctx, key)
	if err != nil {
		return 0, AccountsStatus{}, err
	}
	if st != qqmusic.QRSigned {
		return st, AccountsStatus{}, nil
	}
	if err := s.a.qqSessionStore.Save(session); err != nil {
		return st, AccountsStatus{}, err
	}
	s.a.qq.SetSession(session)
	s.a.qqMu.Lock()
	s.a.qqGen++
	s.a.qqExpired = false
	s.a.qqExpiredUIN = ""
	s.a.qqMu.Unlock()
	notify()
	return st, s.a.knownAccountsStatus(), nil
}

// QQMusicVerify checks the current QQ Music session against the gateway,
// refreshing its membership or clearing an expired session for re-scan.
func (s *Accounts) QQMusicVerify(ctx context.Context) (AccountsStatus, error) {
	s.a.qqMu.Lock()
	gen := s.a.qqGen
	s.a.qqMu.Unlock()
	sess := s.a.qq.Session()
	if !sess.SignedIn() {
		return s.a.knownAccountsStatus(), qqmusic.ErrSignedOut
	}
	verified, err := s.a.qq.VerifySession(ctx, sess)
	if err != nil {
		if errors.Is(err, qqmusic.ErrSignedOut) {
			s.a.expireQQMusic(gen, sess.UIN)
		}
		return s.a.knownAccountsStatus(), err
	}
	s.a.qqMu.Lock()
	if s.a.qqGen != gen {
		s.a.qqMu.Unlock()
		return s.a.knownAccountsStatus(), context.Canceled
	}
	s.a.qqExpired = false
	s.a.qqExpiredUIN = ""
	s.a.qqMu.Unlock()
	if err := s.a.qqSessionStore.Save(verified); err != nil {
		return s.a.knownAccountsStatus(), err
	}
	s.a.qq.SetSession(verified)
	notify()
	return s.a.knownAccountsStatus(), nil
}

// QQMusicLogout signs out of QQ Music, forgetting the kept session.
func (s *Accounts) QQMusicLogout(ctx context.Context) error {
	s.a.qq.SetSession(qqmusic.Session{})
	s.a.qqMu.Lock()
	s.a.qqGen++
	s.a.qqExpired = false
	s.a.qqExpiredUIN = ""
	s.a.qqMu.Unlock()
	err := s.a.qqSessionStore.Clear()
	notify()
	return err
}
