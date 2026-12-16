package qqmusic

// TODO(#110): the signed-in account's personal playlists and favorites are
// not implemented yet. They belong in this package behind these boundaries,
// separate from playback and without UI until complete:
//
//   func (c *Client) UserPlaylists(ctx context.Context, uin string) ([]media.Playlist, error)
//   func (c *Client) LikedSongs(ctx context.Context, uin string) ([]media.Track, error)
//
// Both should ask the musicu gateway as the session (Client.SetSession),
// parse QQ Music's playlist and favorite modules, and return ErrSignedOut
// when the session lacks UIN or Key. Profile and membership refreshes can
// live beside them to update Session.VIP.
