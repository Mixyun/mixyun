package tui

import (
	"context"
	"time"

	"github.com/fzn0x/mixmusic/internal/core/catalog"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/netease"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// QueueItem is a single track entry in the player queue.
type QueueItem struct {
	UID   string
	Track media.Track
}

// Snapshot is an immutable snapshot of player state for rendering.
type Snapshot struct {
	Track      *media.Track
	Playing    bool
	Loading    bool
	Live       bool
	Position   time.Duration
	CapturedAt time.Time
	Duration   time.Duration
	Speed      float64
	Volume     float64
	Muted      bool
	Shuffle    bool
	Repeat     player.Repeat
	Queue      []QueueItem
	Index      int
	Error      string

	RemoteMode bool
	RemoteName string
}

// LyricsBundle holds a track's lyrics plus optional aligned translation and
// romanization prepared according to settings.Lyrics.
type LyricsBundle struct {
	Lyrics       lyrics.Lyrics
	Translations []string
	Romanized    []string
	RomanizeOnly bool
	OffsetMs     int
}

// ServicePlaylistGroup groups playlists from one streaming/local service.
type ServicePlaylistGroup struct {
	Service   string
	Playlists []media.Playlist
}

// AccountStatus describes a service's sign-in status for the Accounts view.
type AccountStatus struct {
	ID          string // "netease", "youtube", "spotify", "navidrome"
	Name        string
	SignedIn    bool
	Detail      string
	SupportsQR  bool
	DesktopOnly bool
}

// QRLogin holds an active NetEase QR login challenge.
type QRLogin struct {
	Key    string
	URL    string
	Matrix [][]bool
}

// Backend abstracts standalone playback and remote-control mode, and is faked
// directly in unit tests.
type Backend interface {
	Settings() settings.Settings
	Snapshot() Snapshot
	Subscribe(fn func()) (cancel func())

	Toggle()
	Next()
	Previous()
	Seek(pos time.Duration)
	ChangeVolume(delta float64)
	ToggleMute()
	ToggleShuffle()
	CycleRepeat()

	PlayEntry(uid string)
	MoveEntry(uid, toUID string)
	RemoveEntry(uid string)
	ClearUpcoming()

	PlayTracks(tracks []media.Track, index int)
	// PlayPartsFrom plays the Bilibili video t is a page of from t's part
	// on, through the video's pages in order; Enter still plays one page.
	PlayPartsFrom(t media.Track)
	Enqueue(t media.Track)

	IsLiked(id string) bool
	ToggleLike(ctx context.Context, t media.Track) (bool, error)

	LikedTracks() []media.Track
	MixyunPlaylists() []media.Playlist
	ServicePlaylists(ctx context.Context) ([]ServicePlaylistGroup, error)
	History() []media.Track
	PlaylistTracks(ctx context.Context, id string) ([]media.Track, error)
	AlbumTracks(ctx context.Context, id string) ([]media.Track, error)
	ArtistTracks(ctx context.Context, id string) ([]media.Track, error)

	SearchFuncs(only media.Source) catalog.SearchFuncs
	RecordSearch(query string)
	Lyrics(ctx context.Context, t media.Track) (LyricsBundle, error)

	AccountStatuses(ctx context.Context) []AccountStatus
	StartNetEaseQR(ctx context.Context) (QRLogin, error)
	CheckNetEaseQR(ctx context.Context, key string) (netease.QRStatus, string, error)

	Flush() error
}
