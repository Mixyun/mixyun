package pluginsources

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"image/png"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

// AuthHooks manages a source's single active account. The plugin keeps its
// credentials and returns profile information and QR challenges to the host.
type AuthHooks struct {
	Status  func(context.Context) (AccountStatus, error)
	SignOut func(context.Context) error
	Start   func(context.Context) (QRChallenge, error)
	Poll    func(context.Context, string) (QRResult, error)
}

type AccountStatus struct {
	source   media.Source
	session  uint64
	SignedIn bool   `json:"signedIn"`
	ID       string `json:"-"` // Source-scoped identity; never publish it in status JSON.
	Name     string `json:"name"`
	Avatar   string `json:"avatar"`
	Benefit  string `json:"benefit"`
}

type QRChallenge struct {
	URL    string   `json:"url"`
	PNG    []byte   `json:"png,omitempty"`
	Matrix [][]bool `json:"-"`
	Key    string   `json:"key"`
}

type QRStatus string

const (
	QRWaiting  QRStatus = "waiting"
	QRConfirm  QRStatus = "confirm"
	QRSignedIn QRStatus = "signedIn"
	QRExpired  QRStatus = "expired"
)

type QRResult struct {
	Status  QRStatus `json:"status"`
	Message string   `json:"message"`
}

// Revision changes when a source registers or unregisters, or its account changes.
func (r *Registry) Revision() uint64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.revision
}

func (r *Registry) entry(source media.Source) (*Entry, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry := r.bySource[source]
	if entry == nil {
		return nil, ErrDisabled
	}
	return entry, nil
}

// An account read must still belong to the same plugin instance and session
// when its asynchronous callback returns. Never hold the lock across JS.
func (r *Registry) accountEntry(source media.Source) (*Entry, uint64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry := r.bySource[source]
	if entry == nil {
		return nil, 0, ErrDisabled
	}
	return entry, entry.accountRevision, nil
}

var ErrAccountChanged = errors.New("plugin account changed; refresh and try again")

func (r *Registry) Account(ctx context.Context, source media.Source) (_ AccountStatus, err error) {
	entry, snapshot, err := (pageTrail{}).begin(ctx, r, source)
	if err != nil {
		return AccountStatus{}, err
	}
	if entry.auth.Status == nil {
		return AccountStatus{}, errors.New("this source has no account")
	}
	defer entry.measure.start(OpAuthStatus)(&err)
	status, err := entry.auth.Status(ctx)
	if err != nil {
		return AccountStatus{}, err
	}
	if !status.SignedIn {
		status = AccountStatus{}
	}
	// Reject malformed identifiers whole: trimming or truncating could merge accounts.
	if !media.ValidPluginNative(status.ID) {
		status.ID = ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := snapshot.checkLocked(ctx, r, entry); err != nil {
		return AccountStatus{}, err
	}
	if entry.accountKnown && (entry.signedIn != status.SignedIn || entry.accountID != status.ID) {
		r.resetAccountLocked(entry)
	}
	entry.accountKnown, entry.signedIn, entry.accountID = true, status.SignedIn, status.ID
	if status.SignedIn {
		status.source, status.session = source, entry.accountRevision
	}
	status.Name = truncateUTF8(strings.TrimSpace(status.Name), 256)
	status.Benefit = truncateUTF8(strings.TrimSpace(status.Benefit), 256)
	status.Avatar = sanitizePageURL(entry, status.Avatar)
	return status, nil
}

func (r *Registry) SignOut(ctx context.Context, source media.Source) (err error) {
	entry, err := r.entry(source)
	if err != nil {
		return err
	}
	if entry.auth.SignOut == nil {
		return errors.New("this source has no account")
	}
	defer entry.measure.start(OpAuthSignOut)(&err)
	if err := entry.auth.SignOut(ctx); err != nil {
		return err
	}
	r.accountChanged(entry)
	return nil
}

func (r *Registry) QRStart(ctx context.Context, source media.Source, generation uint64) (_ QRChallenge, err error) {
	entry, snapshot, err := (pageTrail{}).begin(ctx, r, source)
	if err != nil {
		return QRChallenge{}, err
	}
	if entry.Generation != generation {
		return QRChallenge{}, ErrDisabled
	}
	if entry.auth.Start == nil {
		return QRChallenge{}, errors.New("this source has no QR sign-in")
	}
	defer entry.measure.start(OpAuthQRStart)(&err)
	qr, err := entry.auth.Start(ctx)
	if err != nil {
		return QRChallenge{}, err
	}
	if qr.PNG != nil {
		if qr.URL != "" {
			return QRChallenge{}, errors.New("ambiguous QR sign-in challenge")
		}
		qr.Matrix = qrPixels(qr.PNG)
		qr.PNG = nil
	} else {
		qr.URL = sanitizePageURL(entry, qr.URL)
	}
	if (qr.URL == "" && qr.Matrix == nil) || !validQRKey(qr.Key) {
		return QRChallenge{}, errors.New("the source returned an invalid QR sign-in challenge")
	}
	if err := snapshot.check(ctx, r, entry); err != nil {
		return QRChallenge{}, err
	}
	return qr, nil
}

// qrPixels reads a provider-issued monochrome QR. The smallest dialog fits
// 140 pixels including four white pixels on each side. Check before decoding.
func qrPixels(raw []byte) [][]bool {
	if len(raw) > 32<<10 {
		return nil
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != cfg.Height || cfg.Width < 21 || (cfg.Width > 132 && cfg.Width != 150) {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	matrix := make([][]bool, cfg.Height)
	dark := 0
	for y := range matrix {
		matrix[y] = make([]bool, cfg.Width)
		for x := range matrix[y] {
			pixel := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if pixel.A != 255 || pixel.R != pixel.G || pixel.G != pixel.B || (pixel.R != 0 && pixel.R != 255) {
				return nil
			}
			if pixel.R == 0 {
				matrix[y][x] = true
				dark++
			}
		}
	}
	if dark == 0 || dark == cfg.Width*cfg.Height {
		return nil
	}
	// QQ Music renders a version 3 code edge-to-edge at 150px. Sample
	// module centers so the dialog can add its own quiet zone.
	if cfg.Width == 150 {
		const n = 29
		modules := make([][]bool, n)
		for y := range modules {
			modules[y] = make([]bool, n)
			for x := range modules[y] {
				modules[y][x] = matrix[(2*y+1)*150/(2*n)][(2*x+1)*150/(2*n)]
			}
		}
		for _, corner := range [][2]int{{0, 0}, {n - 7, 0}, {0, n - 7}} {
			for y := range 7 {
				for x := range 7 {
					d := min(x, y, 6-x, 6-y)
					if modules[corner[1]+y][corner[0]+x] != (d != 1) {
						return nil
					}
				}
			}
		}
		return modules
	}
	return matrix
}

func (r *Registry) QRPoll(ctx context.Context, source media.Source, generation uint64, key string) (_ QRResult, err error) {
	entry, snapshot, err := (pageTrail{}).begin(ctx, r, source)
	if err != nil {
		return QRResult{}, err
	}
	if entry.Generation != generation {
		return QRResult{}, ErrDisabled
	}
	if entry.auth.Poll == nil || !validQRKey(key) {
		return QRResult{}, errors.New("invalid QR sign-in request")
	}
	defer entry.measure.start(OpAuthQRPoll)(&err)
	result, err := entry.auth.Poll(ctx, key)
	if err != nil {
		return QRResult{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := snapshot.checkLocked(ctx, r, entry); err != nil {
		return QRResult{}, err
	}
	switch result.Status {
	case QRSignedIn:
		r.resetAccountLocked(entry)
	case QRWaiting, QRConfirm, QRExpired:
	default:
		return QRResult{}, errors.New("the source returned an invalid QR sign-in status")
	}
	result.Message = truncateUTF8(strings.TrimSpace(result.Message), 512)
	return result, nil
}

func validQRKey(key string) bool { return len(key) <= 512 && strings.TrimSpace(key) != "" }

func (r *Registry) accountChanged(entry *Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.bySource[entry.Source] == entry {
		r.resetAccountLocked(entry)
	}
}

func (r *Registry) resetAccountLocked(entry *Entry) {
	entry.revokeLikes()
	entry.accountKnown, entry.signedIn, entry.accountID = false, false, ""
	r.dropTracks(entry.Source)
	r.revision++
	entry.accountRevision = r.revision
	entry.details = nil
	entry.access = nil
	entry.quality = nil
	for token, held := range r.held {
		if held.Source == entry.Source {
			delete(r.held, token)
		}
	}
}

// PersonalPlaylists returns the source's playlist summaries for Library.
func (r *Registry) PersonalPlaylists(ctx context.Context, source media.Source) (_ []media.Playlist, err error) {
	entry, snapshot, err := (pageTrail{}).begin(ctx, r, source)
	if err != nil {
		return nil, err
	}
	if entry.playlists == nil {
		return nil, errors.New("this source has no personal playlists")
	}
	defer entry.measure.start(OpLibraryPlaylists)(&err)
	lists, err := entry.playlists(ctx)
	if err != nil {
		return nil, err
	}
	out := playlistSummaries(entry, lists, 1000)
	if err := snapshot.check(ctx, r, entry); err != nil {
		return nil, err
	}
	return out, nil
}

func playlistSummaries(entry *Entry, lists []media.Playlist, limit int) []media.Playlist {
	out := make([]media.Playlist, 0, min(len(lists), limit))
	seen := make(map[string]bool)
	for _, p := range lists {
		if len(out) == limit {
			break
		}
		p.TrackCount = max(p.TrackCount, len(p.Tracks))
		p.Tracks = nil
		p = sanitizePlaylist(entry, p)
		if p.ID == "" || seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		out = append(out, p)
	}
	return out
}

// HomeShelf carries tracks and playlist summaries for a native Home shelf.
type HomeShelf struct {
	Key       string           `json:"key"`
	Title     string           `json:"title"`
	Tracks    []media.Track    `json:"tracks"`
	Playlists []media.Playlist `json:"playlists"`
}

func (r *Registry) Home(ctx context.Context, source media.Source) (_ []media.Shelf, err error) {
	entry, snapshot, err := (pageTrail{}).begin(ctx, r, source)
	if err != nil || entry.home == nil {
		return nil, err
	}
	defer entry.measure.start(OpHome)(&err)
	shelves, err := entry.home(ctx)
	if err != nil {
		return nil, err
	}
	var cache []media.Track
	var out []media.Shelf
	seen := make(map[string]bool)
	for _, shelf := range shelves {
		key, title := strings.TrimSpace(shelf.Key), truncateUTF8(strings.TrimSpace(shelf.Title), 256)
		if !media.ValidPluginNative(key) || key == "personal-playlists" || title == "" || seen[key] {
			continue
		}
		sh := media.Shelf{Key: key, Title: title, Source: source}
		tracks := sanitizeTracks(entry, shelf.Tracks, 40)
		for i := range tracks {
			sh.Items = append(sh.Items, media.Item{Kind: media.ItemTrack, Track: &tracks[i]})
		}
		cache = append(cache, tracks...)
		if entry.Playlist {
			for _, p := range playlistSummaries(entry, shelf.Playlists, 40-len(sh.Items)) {
				sh.Items = append(sh.Items, media.Item{Kind: media.ItemPlaylist, Playlist: &p})
			}
		}
		if len(sh.Items) > 0 {
			seen[key] = true
			out = append(out, sh)
		}
		if len(out) == 12 {
			break
		}
	}
	if err := snapshot.publish(ctx, r, entry, cache); err != nil {
		return nil, err
	}

	return out, nil
}

// Tags returns a source's additional labels for the host's roam page.
func (r *Registry) Tags(ctx context.Context, source media.Source) (_ []string, err error) {
	entry, snapshot, err := (pageTrail{}).begin(ctx, r, source)
	if err != nil {
		return nil, err
	}
	if entry.roamTags == nil {
		return nil, nil
	}
	defer entry.measure.start(OpRoamTags)(&err)
	tags, err := entry.roamTags(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	seen := map[string]bool{}
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		key := strings.ToLower(tag)
		if tag == "" || len(tag) > 200 || key == "liked" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, tag)
		if len(out) == 40 {
			break
		}
	}
	if err := snapshot.check(ctx, r, entry); err != nil {
		return nil, err
	}
	return out, nil
}
