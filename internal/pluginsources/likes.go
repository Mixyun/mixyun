package pluginsources

import (
	"context"
	"errors"

	"github.com/fzn0x/mixmusic/internal/media"
)

var ErrLikeConsent = errors.New("allow favorite changes for this signed-in account first")

// LikeGrant belongs to one explicit approval in this process. Keep it with
// the initiating UI, never in plugin storage, a sync file or a retry queue.
type LikeGrant struct {
	source   media.Source
	revision uint64
	account  string
	ctx      context.Context
	cancel   context.CancelFunc
}

// AllowLikes is called by the host only after confirmation of the account
// shown by Account. Reopening a session, even for the same ID, needs consent.
func (r *Registry) AllowLikes(source media.Source, shown AccountStatus) (*LikeGrant, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.bySource[source]
	if e == nil {
		return nil, ErrDisabled
	}
	if e.setLiked == nil || !shown.SignedIn || shown.ID == "" {
		return nil, ErrLikeConsent
	}
	if shown.session != e.accountRevision || shown.source != source || !e.signedIn || shown.ID != e.accountID {
		return nil, ErrAccountChanged
	}
	e.revokeLikes()
	ctx, cancel := context.WithCancel(context.Background())
	e.grant = &LikeGrant{source: source, revision: e.accountRevision, account: shown.ID, ctx: ctx, cancel: cancel}
	return e.grant, nil
}

// revokeLikes runs under the registry lock. Cancellation stops pending work;
// a service may already have accepted a request in flight.
func (e *Entry) revokeLikes() {
	if e.grant != nil {
		e.grant.cancel()
		e.grant = nil
	}
}

func (r *Registry) RevokeLikes(source media.Source) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.bySource[source]; e != nil {
		e.revokeLikes()
	}
}

// ReleaseLikes ends a one-shot approval without revoking a newer one.
func (r *Registry) ReleaseLikes(g *LikeGrant) {
	if g == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.bySource[g.source]; e != nil && e.grant == g {
		e.revokeLikes()
	}
}

func (r *Registry) likeWriter(g *LikeGrant) (*Entry, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e := r.bySource[g.source]
	if e == nil || e.grant != g || e.accountRevision != g.revision || e.accountID != g.account {
		return nil, ErrLikeConsent
	}
	return e, nil
}

// LikeWriter sets an absolute state, never a toggle. The plugin must check
// expectedAccount against the same credentials used for the write.
type LikeWriter func(ctx context.Context, nativeID string, liked bool, expectedAccount string) error

// SetLiked dispatches only a host-authorized action. Local library changes,
// plugin API calls and assistant commands do not implicitly use a grant.
func (r *Registry) SetLiked(ctx context.Context, g *LikeGrant, track media.Track, liked bool) (err error) {
	if g == nil {
		return ErrLikeConsent
	}
	source, id, err := media.ParseID(track.ID)
	if err != nil || source != g.source || track.Source != source {
		return media.ErrBadID
	}
	if _, err = r.likeWriter(g); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(g.ctx, cancel)
	defer stop()
	if err := ctx.Err(); err != nil {
		return err
	}
	status, err := r.Account(ctx, source)
	if err != nil {
		return err
	}
	if !status.SignedIn || status.ID != g.account || status.session != g.revision {
		return ErrAccountChanged
	}
	e, err := r.likeWriter(g)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	defer e.measure.start("library.setLiked")(&err)
	if err := e.setLiked(ctx, id, liked, g.account); err != nil {
		return err
	}
	_, err = r.likeWriter(g)
	return err
}
