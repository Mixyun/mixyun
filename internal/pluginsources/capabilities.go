package pluginsources

// Capabilities names the operations registered for one source. These are
// host-defined names, independent of the account and of recent failures.
func (e Entry) Capabilities() []string {
	names := []string{"search", "resolve"}
	for _, op := range []struct {
		name    string
		enabled bool
	}{
		{"selectQuality", e.SelectQuality}, {"lyrics", e.Lyrics}, {"album", e.Album}, {"artist", e.Artist}, {"playlist", e.Playlist}, {"playlistPage", e.PlaylistPage},
		{"radio", e.Radio}, {"suggestions", e.Suggestions}, {"comments", e.Comments},
		{"auth.status", e.Auth}, {"auth.signOut", e.Auth}, {"auth.qr.start", e.QR}, {"auth.qr.poll", e.QR},
		{"library.playlists", e.LibraryLists}, {"library.liked", e.LibraryLiked}, {"library.likedPage", e.LibraryLikedPage}, {"library.setLiked", e.CanSetLiked},
		{"roamTags", e.RoamTags}, {"roam", e.Roam}, {"home", e.Home}, {"availabilityBatch", e.Availability},
		{"metadataBatch", e.MetadataBatch}, {"metadata", e.Metadata && !e.MetadataBatch},
	} {
		if op.enabled {
			names = append(names, op.name)
		}
	}
	return names
}
