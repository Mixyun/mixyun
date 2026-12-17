package app

import (
	"context"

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
	ent := s.Entitlement()
	return QQMusicAccount{SignedIn: s.SignedIn(), UIN: s.UIN, VIP: ent.VIP, Level: ent.MaxLevel}
}

// qqmusicStream finds the audio of a QQ Music song in quality, as the
// resolver asks.
func (a *App) qqmusicStream(ctx context.Context, mid string, quality stream.Quality) (stream.Stream, error) {
	return engine.ResolveQQMusicStream(ctx, a.qq, mid, engine.QQMusicLevel(quality))
}

// QQMusicQR creates a QR login challenge for QQ Music. The UI of accounts
// does not show it yet: the session side is ready for it, and for tests.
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
	notify()
	return st, s.a.knownAccountsStatus(), nil
}

// QQMusicLogout signs out of QQ Music, forgetting the kept session.
func (s *Accounts) QQMusicLogout(ctx context.Context) error {
	s.a.qq.SetSession(qqmusic.Session{})
	err := s.a.qqSessionStore.Clear()
	notify()
	return err
}
