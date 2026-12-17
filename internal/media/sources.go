package media

// PlaybackRoute describes how a recording reaches the player. Spotify can
// use its own device or a matched stream, depending on the user's settings.
type PlaybackRoute uint8

const (
	NoPlayback PlaybackRoute = iota
	NativeStream
	SpotifyPlayback
	LocalFile
	NASFile
	JellyfinFile
	// PluginPlayback is a stream supplied by a plugin source, resolved
	// and validated by the main program before the engine opens it.
	PluginPlayback
)

// SourceInfo describes capabilities implemented by Mixyun. Account state,
// playlist ownership and individual track rights are checked at request time.
// An empty Setting means the service has no independent visibility switch.
type SourceInfo struct {
	Prefix string
	// Name is the source's display name, for a plugin source whose
	// plugin supplies it; built-in sources name themselves in the UI.
	Name          string
	Setting       string
	Playback      PlaybackRoute
	Search        bool
	Suggestions   bool
	NativeLyrics  bool
	SelectQuality bool
	Playlists     bool
	SyncLikes     bool
	Radio         bool
}

// These persisted keys differ from media IDs for files and YouTube Music.
const (
	BilibiliSetting     = "bilibili"
	QQMusicSetting      = "qqmusic"
	KugouSetting        = "kugou"
	NetEaseSetting      = "netease"
	SpotifySetting      = "spotify"
	YouTubeMusicSetting = "youtubeMusic"
	FilesSetting        = "files"
	NASSetting          = "nas"
	JellyfinSetting     = "jellyfin"
)

var sources = map[Source]SourceInfo{
	SourceYouTube: {
		Prefix: "yt", Setting: YouTubeMusicSetting, Playback: NativeStream,
		Search: true, Suggestions: true, NativeLyrics: true, SelectQuality: true,
		Playlists: true, SyncLikes: true, Radio: true,
	},
	SourceNetEase: {
		Prefix: "ne", Setting: NetEaseSetting, Playback: NativeStream,
		Search: true, Suggestions: true, NativeLyrics: true, SelectQuality: true,
		Playlists: true, Radio: true,
	},
	SourceSpotify: {
		Prefix: "sp", Setting: SpotifySetting, Playback: SpotifyPlayback,
		Search: true, Playlists: true, SyncLikes: true, Radio: true,
	},
	SourceBilibili:  {Prefix: "bv", Setting: BilibiliSetting, Playback: NativeStream, Search: true, SelectQuality: true, Playlists: true},
	SourceQQMusic:   {Prefix: "qq", Setting: QQMusicSetting, Playback: NativeStream, Search: true, NativeLyrics: true},
	SourceKugou:     {Prefix: "kg", Setting: KugouSetting, Playback: NativeStream, Search: true},
	SourceNavidrome: {Prefix: "nd", Playback: NativeStream, Search: true},
	SourceJellyfin:  {Prefix: "jf", Setting: JellyfinSetting, Playback: JellyfinFile, Search: true, Playlists: true},
	SourceNAS:       {Prefix: "nas", Setting: NASSetting, Playback: NASFile, Search: true},
	SourceFile:      {Prefix: "file", Setting: FilesSetting, Playback: LocalFile, Search: true, NativeLyrics: true},

	SourceLocal: {Prefix: "mx", Playlists: true},
}

// Info returns a copy. Unknown sources have no capabilities.
func (s Source) Info() SourceInfo {
	if info, ok := sources[s]; ok {
		return info
	}
	if info, ok := pluginInfo(s); ok {
		return info
	}
	return SourceInfo{}
}

// RecordingSource recovers the service of older queue entries with only an ID.
func (t Track) RecordingSource() Source {
	source, _, err := ParseID(t.ID)
	if err != nil {
		return t.Source
	}
	if t.Source != "" && t.Source != source {
		return ""
	}
	return source
}

func (t Track) CanStartRadio() bool {
	return t.RecordingSource().Info().Radio && !t.IsEpisode()
}
