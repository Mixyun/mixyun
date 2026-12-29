package pluginsources

// Operation names are shared by registration, measurement and diagnostics.
const (
	OpSearch            = "search"
	OpResolve           = "resolve"
	OpSelectQuality     = "selectQuality"
	OpLyrics            = "lyrics"
	OpAlbum             = "album"
	OpArtist            = "artist"
	OpPlaylist          = "playlist"
	OpPlaylistPage      = "playlistPage"
	OpRadio             = "radio"
	OpSuggestions       = "suggestions"
	OpComments          = "comments"
	OpAuthStatus        = "auth.status"
	OpAuthSignOut       = "auth.signOut"
	OpAuthQRStart       = "auth.qr.start"
	OpAuthQRPoll        = "auth.qr.poll"
	OpLibraryPlaylists  = "library.playlists"
	OpLibraryLiked      = "library.liked"
	OpLibraryLikedPage  = "library.likedPage"
	OpLibrarySetLiked   = "library.setLiked"
	OpRoamTags          = "roamTags"
	OpRoam              = "roam"
	OpHome              = "home"
	OpAvailabilityBatch = "availabilityBatch"
	OpMetadataBatch     = "metadataBatch"
	OpMetadata          = "metadata"
)

// Features is the immutable capability snapshot shared by the registry,
// media integration and diagnostics. It contains no callbacks or account data.
type Features struct {
	Comments         bool
	MetadataBatch    bool
	Availability     bool
	Metadata         bool
	SelectQuality    bool
	Lyrics           bool
	Album            bool
	Artist           bool
	Playlist         bool
	PlaylistPage     bool
	Radio            bool
	Suggestions      bool
	Roam             bool
	RoamTags         bool
	Auth             bool
	QR               bool
	LibraryLists     bool
	LibraryLiked     bool
	LibraryLikedPage bool
	CanSetLiked      bool
	Home             bool
}

func (opt Options) features() Features {
	return Features{
		Comments:         opt.Comments != nil,
		MetadataBatch:    opt.MetadataBatch != nil,
		Availability:     opt.AvailabilityBatch != nil,
		Metadata:         opt.Metadata != nil || opt.MetadataBatch != nil,
		SelectQuality:    opt.SelectQuality,
		Lyrics:           opt.Lyrics != nil,
		Album:            opt.Album != nil,
		Artist:           opt.Artist != nil,
		Playlist:         opt.Playlist != nil,
		PlaylistPage:     opt.PlaylistPage != nil,
		Radio:            opt.Radio != nil,
		Suggestions:      opt.Suggestions != nil,
		Roam:             opt.Roam != nil,
		RoamTags:         opt.RoamTags != nil,
		Auth:             opt.Auth.Status != nil,
		QR:               opt.Auth.Start != nil,
		LibraryLists:     opt.Playlists != nil,
		LibraryLiked:     opt.Liked != nil,
		LibraryLikedPage: opt.LikedPage != nil,
		CanSetLiked:      opt.SetLiked != nil,
		Home:             opt.Home != nil,
	}
}

// Capabilities names the operations registered for one source. These are
// host-defined names, independent of the account and of recent failures.
func (e Features) Capabilities() []string {
	names := []string{OpSearch, OpResolve}
	for _, op := range []struct {
		name    string
		enabled bool
	}{
		{OpSelectQuality, e.SelectQuality}, {OpLyrics, e.Lyrics}, {OpAlbum, e.Album}, {OpArtist, e.Artist}, {OpPlaylist, e.Playlist}, {OpPlaylistPage, e.PlaylistPage},
		{OpRadio, e.Radio}, {OpSuggestions, e.Suggestions}, {OpComments, e.Comments},
		{OpAuthStatus, e.Auth}, {OpAuthSignOut, e.Auth}, {OpAuthQRStart, e.QR}, {OpAuthQRPoll, e.QR},
		{OpLibraryPlaylists, e.LibraryLists}, {OpLibraryLiked, e.LibraryLiked}, {OpLibraryLikedPage, e.LibraryLikedPage}, {OpLibrarySetLiked, e.CanSetLiked},
		{OpRoamTags, e.RoamTags}, {OpRoam, e.Roam}, {OpHome, e.Home}, {OpAvailabilityBatch, e.Availability},
		{OpMetadataBatch, e.MetadataBatch}, {OpMetadata, e.Metadata && !e.MetadataBatch},
	} {
		if op.enabled {
			names = append(names, op.name)
		}
	}
	return names
}
