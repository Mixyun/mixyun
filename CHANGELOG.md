# Changelog

All notable changes to MixYun are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [1.0.0-beta.1] - 2027-01-01

Mixyun 1.0 Beta 1 是混云首个公开测试版。打开「市场 → 插件」安装音源，本地音乐也在这里。
从 0.9.1 升级后，请先确认常用音源已安装并启用。

- 搜一次就能比较同一录音的多个来源。播放中可以切换音源或音质，接着原来的进度听。
- 在「漫游」选择熟悉、均衡或探索，查看每首歌的推荐理由。
- 在「正在播放」为单曲选择歌词来源、校准时间。打开曲目菜单的「音质分析」，查看本地文件或在线音频的频谱和波形。
- 在[问题反馈](https://github.com/Mixyun/mixyun/issues)中附上系统、音源插件版本和复现步骤，帮助我们排查问题。

**Upgrading from 0.9.1** — Install and enable your sources in Marketplace › Plugins,
including Local Music for folders on your computer. This first public beta
brings grouped search results, live source and quality switching, personal
Roam, per-track lyric timing and audio analysis for files and streams.

### Added

- Use marketplace plugins to browse Bilibili favorites and play parts of
  a video, index WebDAV folders with embedded artwork and matching LRC files,
  or search a Jellyfin library and play original files with seeking
  (#122, #127, #158, #161–#163, #165, #168, #169, #172, #175).
- Control a running player from the terminal, edit its queue, query lyrics
  and manage local playlists. Run `mixyun daemon` for headless playback
  or use `mixyun --help` to see the available commands (#148–#150, #164).
- Manage marketplace sources and install music source and lyrics plugins.
  Source plugins can request a quality level, provide their own lyrics and
  report recording details for verification (#177–#179, #181).
- AI assistants can list desktop catalog sources and sign-in status,
  search a specific source including plugins, queue the chosen recording
  and read the current lyric line with its timing (#110).
- Add an optional plugin API for account-specific favorite changes. The host
  requires separate session consent before dispatching a change (#110).
- Add one-time confirmation for changing favorites from the track menu
  on supported plugin services, independently of local likes (#110).
- Add a desktop per-track lyrics source, recording confirmation, and timing
  dialog on the lyrics panel and now-playing page, persisting choices
  without interrupting playback or changing the queue (#110).
- Jump to the previous or next synced lyric with Alt+Up or Alt+Down
  (Option on macOS). Change the keys in Settings › Shortcuts (#110).
- Music source plugins can show provider-issued QR images in the desktop
  sign-in dialog (#110).
- Choose a preferred version in grouped search results, or separate a
  mismatched version and exclude it from source switching. Expanded rows
  show known audio quality, including the active stream format (#110).
- Add desktop Roam mode switching (Familiar, Balanced, Explore),
  recommendation reasons, local preference learning with privacy controls,
  negative feedback with undo, and taste-profile summary, export and clear
  controls (#110).
- Desktop search results now group high-confidence cross-platform matches
  into expandable recording rows, showing available sources, version tags,
  and quality/availability indicators while allowing manual source picking
  without altering original playlist or track IDs (#110).
- Switch audio sources in an expanded search result for the current
  recording, keeping the queue, playback position and pause state (#110).
- Turn on automatic source switching in Playback settings to try up to
  two other sources for the same recording after playback fails (#110).
- Use the CLI to manage local likes, create and add to MixYun playlists,
  set streaming quality and choose an audio output on the running desktop,
  TUI or daemon (#110).
- MixYun's built-in Roam page is back as a core feature: it aggregates
  candidates from local files, the local library and every enabled music
  source or plugin, ranks them with the local Favourite/Balanced/Explore
  modes, and shows recommendation reasons and the local taste profile
  without requiring any plugin (#208, #110).
- Audio-source plugins can offer QR sign-in in Accounts, personal playlists
  and likes in Library, and candidates for MixYun's built-in Roam (#208).
- Optionally pause music when another app plays audio and resume when it
  stops, unless you paused manually. Turn this on in Settings › Playback or
  with `mixyun auto-pause on`. On desktop, MixYun waits 1.5 seconds before
  pausing so short notifications can pass. It checks playback status
  without recording audio.
- Open **Audio analysis** from a track’s menu or Track info to explore its
  spectrogram and channel waveforms, check levels and look for signs of
  filtering in a local file, download or complete offline copy.
- Add optional Automix in Playback settings, with beat matching, loop
  transitions, key matching and a countdown. Crossfades can skip silence
  at the edges of songs.
- Let cover colours flow with the beat in Now Playing and full-screen
  lyrics, easing to a stop on pause and staying still in power saver
  or with reduced motion. The background follows the display by default. Set
  a frame rate limit in Settings › Appearance to save power.
- The desktop welcome guide walks through setup and offers a prompt to
  connect a personal agent. Reopen it in Settings → General.
- Change streaming quality during playback on YouTube Music and supported
  plugins. The current track keeps playing until the new audio is ready,
  and stays on the original stream if the change fails.
- Home recommends up to 40 songs from your likes, listening history and
  playlists. Recent plays and skips help balance discoveries and familiar
  songs in personal roam.
- 歌词翻译支持填写 HTTP 大模型服务地址，连接非本机 HTTP 服务时会提示明文传输风险。
- Add a Custom lyrics style in Settings › Lyrics style, with controls for the
  lyrics page's font, weight, line height, fade, blur, glow, cover corners and
  text size; all styles shape the lyrics page, with a live preview and reset
  to defaults.
- Limit the full-screen lyrics stage to large-screen devices such as tablets,
  unfolded foldables and TVs; desktop builds no longer show it.
- Select songs across sources to add them to or remove them from MixYun’s
  local likes together. Favorites on music services stay unchanged.
- The plugin marketplace shows the built-in brand mark of a plugin's music
  source on its card, keeping the default puzzle piece for plugins that
  are not music sources.
- Music-source plugins on the marketplace show their account state or a
  QR sign-in button. A plugin that is not installed yet can be installed,
  enabled and signed in from its card without opening Settings › Accounts.
- **Audio analysis** now works for online streams: YouTube Music, plugin sources, NAS and Jellyfin are read block by block over the network without interrupting playback, and a playing plugin track reuses its prepared stream. Closing the dialog stops the scan, and **Check again** retries a failed stream.
- Read the latest comments from a song’s source in the desktop song menu.
  Plugin diagnostics also lists registered capabilities before their first use.
- Open the information icon in Settings → Plugins to check each plugin’s
  call counts, response times and recent errors. Copy a diagnostic summary
  or retry an individual failed plugin.
- Home combines recommendations from music plugins in MixYun Picks. Personal
  roam can discover similar songs from a service's likes before you have
  played anything locally. Both respect your preferred versions.
- Liked songs from plugins load as you scroll. Search, Play, Shuffle and
  Download use all available pages. Retry a failed page at the end of the list.
- Open supported plugin playlists as soon as the first tracks arrive. Follow
  loading progress and retry a failed page without starting over.
- Load more songs from individual plugin sources in the Songs tab of
  search results. A failed page can be retried without losing earlier songs.
- Sign out of a music source or disconnect a server from its marketplace
  card or Settings › Plugins. The plugin stays installed and enabled.
- Explore a taste map in Stats and Your year. Select an artist to see
  who you play together, or a line to see how often two artists share a
  track or follow one another in your listening history.

### Changed

- Search results appear as each service responds. Play the first matches
  while other sources load and retry an individual failed source. In the
  terminal, press `R` to retry the first failure (#129, #131).
- The Now Playing backdrop follows the cover palette and respects reduced
  motion. Long lyrics wrap on wide windows. Desktop and mobile share a
  new cloud-and-headphones icon (#108, #185).
- Run the terminal player with `mixyun`. Archives include `mixyun-tui`
  for existing scripts. On Linux use `playerctl -p mixyun`. The terminal
  supports mouse seeking, volume scrolling and in-place search editing
  (#109, #130, #131).
- **Plugin compatibility:** plugins must declare permissions for playback,
  network access, storage and notifications as needed. Older plugins may
  need an updated manifest. Authors can specify `apiMin` and `apiMax`
  (#181).
- On phones, the labelled tabs remember your place in Home, Roam, Library
  and Settings. Search from Home, swipe through
  result categories, tap a Roam mode, and use the bottom sheet for track
  actions. Playback controls stay visible while you read lyrics.
  You can save a plugin’s sign-in QR code for a scanner that reads photos.
- On Android, the system Back button or gesture dismisses the top sheet
  or clears a selection before returning to the previous page.
  The player bar appears when there is music to play.
  Pausing keeps the page, tabs and lyrics in place. Swipe the cover or
  title to skip or go back, or tap Queue to play an upcoming track, open
  its menu, or drag its handle to reorder it. Now playing fills the screen with
  colours from the cover. Swipe left for lyrics, right for the cover, and
  open the half-height queue from either player. Cards, buttons and sheets
  use continuous superellipse corners (#63).
- 正在播放页根据封面明暗调整背景遮罩，改善深色主题下亮封面和浅色主题下暗封面的歌词可读性。
- Search, library, album and playlist pages leave more room for song titles
  at larger text sizes. Expand a search result to compare sources and audio
  quality, and retry a failed service beside its error (#110).
- Home and Roam share a more compact header and adapt their columns to
  text size. Play a library pick directly from Roam, or start a continuous
  mix. The mode description stays visible as you adjust the slider (#110).
- On Linux, hiding or minimizing the player can return more unused memory
  to the system (#110).
- 正在播放页根据歌词栏宽度调整字号和留白，拉开相邻歌词组的间距，并提高当前行译文的对比度。
- Keep playlists reachable in short windows, leave more space for the
  playing title, and fit settings around the queue and larger text (#110).
- 正在播放页将歌名与封面放在一起，窄窗并排显示封面和歌曲信息，为歌词和底部播放控件留出更多空间。
- 正在播放页为缺少封面的歌曲显示唱片图标，查找歌词时、未找到歌词或播放纯音乐时都能切换歌词来源，加载失败后可直接重试。
- The marketplace asks again before a plugin update adds permissions and
  refuses downloads that request more than the listing showed (#110).
- Track info shows the quality requested from supported plugins, including
  automatic data saver, and any tier, bitrate and limits reported by the
  plugin separately from the decoded format (#110).
- Personal Roam spaces out songs by the same artist across albums and
  queue refills when other artists have similarly ranked songs (#110).
- Use optional source metadata, local tags and NAS indexes to match genre, language, release decade and mood in personal Roam.
- Choose Familiar, Balanced, or Explore, preview library picks, and start Roam separately. See upcoming songs and recommendation reasons in place of tag directories.
- Roam mixes genre recommendations with search results, remembers the
  last 60 recordings across batches and keeps distinct versions. With
  autoplay on, a local or NAS track can also lead into the next batch
  (#110).
- 在「设置 → 外观 → 音频频谱」中可关闭频谱，或选择封面底部、封面顶部、播放栏上方。暂停时封面轻微收拢，切歌时背景色平滑过渡。静音时频谱降低刷新频率，开启减少动效后停止跳动。
- Enabled audio-source plugins appear on Home, and supported personal
  playlists show there. Plugin favorites and playlists share the Library's
  existing lists with local favorites and mixes (#208).
- Home and Library now show Bilibili folders you created separately from
  collections and folders you follow. Scroll down to see both sections.
- Desktop Settings show values and warnings at a glance. Turn on Show help
  to read setup steps and explanations in any section. Search also finds
  settings by their hidden descriptions.
- Desktop Home fits more music on screen. Shortcuts share a row in wide
  windows, Recently played shows up to three rows of songs, and covers
  gently zoom on hover in card layouts.
- Downloads default to the best available audio even when playback uses
  data saver. Choose a separate download quality in Settings › Storage ›
  Downloads.
- Search and Your mixes now match the other buttons in the collapsed
  sidebar. Opening search keeps the navigation icons in place.
- The floating desktop player blurs the page beneath it and centers the
  playback controls. Click the cover or a gap in the bar to expand it
  into Now Playing. The cover, song details and controls move into place
  together and return to the bar when you go back.
- The Home tab that brings all sources together is now called Mixed.
- Lyrics translated by a language model arrive faster: the song is sent
  in parallel batches of 20 lines, and languages MixYun romanizes itself
  no longer ask the model for romanization.
- The marketplace now downloads its catalog and plugins from mixyun.cc.
  Plugins installed from the previous official address can update in place.
- Move release checks and marketplace links to the MixYun organization and recognize installations from the previous GitHub registry.
- Desktop Now Playing puts playback controls under the cover and gives
  lyrics the full window height. Move the pointer anywhere to show the
  navigation, toolbar, lyrics tools and full-screen button together.
  They hide when the pointer leaves or stays still for three seconds.
  The queue replaces the lyrics until closed, showing the next cover
  above a numbered track list without changing the library sidebar.
- 桌面「正在播放」页在前奏中预览首句，用三个圆点提示开唱进度。播放时突出当前句，悬停可看清单句，滚动或选句分享时整栏恢复清晰。停下滚动后，即使还在唱同一句，歌词也会回到当前位置。
- Open mixyun.cc from Settings › About. The assistant and colour file
  help links now open their setup guides on the new website.
- On phones, playback and four navigation tabs share one floating bar.
  Open the menu at the top left for settings, accounts and plugins.
  Roam, search, the library, playlists and Now Playing have refreshed
  layouts, with a larger queue and a synced line below the cover.
- 默认开启智能混音，正在播放页的背景遮罩默认浓度从 55% 调至 50%。已保存的设置保持不变。
- Scroll playlists and liked songs at the same speed as other pages.
  Search and sort stay above the tracks as you scroll. Long lists, the
  queue and album shelves build their contents as they come into view.
- Removed the desktop lyrics sidebar and its shortcut. Lyrics links now
  open Now Playing, leaving the queue as it was.
- The desktop player bar aligns with the page above it. Settings stays at the bottom of the sidebar in place of the duplicate now playing cover.
- Desktop search moves above Home in the sidebar. In a collapsed sidebar, click the magnifier or press Ctrl+F (Command+F on Mac) to expand the field.
- Choose built-in, local and community themes in Marketplace › Themes.
  Settings › Appearance links there and keeps automatic switching and
  theme options together.
- Keep visible track rows mounted while scrolling a playlist to reduce loading and allocations.
- Choose your browser when signing in to YouTube Music on desktop. Open
  YouTube Music in Chrome or another supported browser and confirm the
  import, or sign in through a temporary Firefox or Zen window.
- Sign in to YouTube Music from the plugin card with Firefox or Zen, or
  import an existing browser session. The dialog closes on success and
  keeps your selection if you need to try again.

### Removed

- Listening rooms have been removed (#112).
- Removed the YouTube Music Explore page. Enabling the source now leaves
  the sidebar and the phone's search screen unchanged.

### Fixed

- Disabled music sources stop receiving search suggestions. Cached lyrics
  respect source settings, and recording matching distinguishes more
  covers, live takes and numbered parts (#128, #167, #182, #183).
- Bilibili favorites retain covers and pagination across repeated entries
  (#176).
- Keep separate YouTube Music playback caches for best quality and data
  saver. Offline playback can use either copy. Clearing or disabling the
  cache also discards pending writes (#110).
- Switching lyric sources refreshes word highlights even when only word
  boundaries change. Full-screen lyrics clear old ball positions and open
  and close immediately with Reduce Motion (#110).
- Word highlights, the bouncing ball and scrolling lyrics stop requesting
  frames when playback progress stalls (#110).
- Refresh expired playback addresses mid-stream when the audio version
  matches. Recheck the queue before preloading or crossfading, and try a
  matching local recording after an offline stall when enabled (#110).
- Reuse valid plugin preloads for the next track. Discard stale audio on
  changes to the queue, effective quality, plugin account or output (#110).
- 播放长节目或放大字号时，进度条两侧的时间保持单行显示。正在播放页的音质摘要也收为一行，悬停可查看完整参数。
- Switching accounts or signing out discards outstanding plugin library
  and Home results from the previous session (#110).
- Refresh the playing format and open Track info on reloads and stereo or
  5.1 switches. Match the active stream after a retry and avoid reporting
  cached surround audio during stereo fallback (#110).
- Keep distinct cuts, concert recordings and remixes separate in search and source switching when their titles match.
- Full-screen lyrics now highlight timed romanized words in sync with
  the original line (#110).
- Terminal and CLI plugin sources no longer deadlock on quit or block the
  player while skipping tracks, cold-start CLI commands find plugin tracks,
  and search source filtering/retry and remote plugin lyrics work correctly
  (#201).
- Plugin catalog calls guard against source re-entry, crypto and fetch
  handle binary views, invalid numbers, redirect cookies and cross-origin
  credentials safely, and plugin source data is cleaned without breaking
  UTF-8 (#202).
- The desktop lyrics choice dialog now keeps timing and source state in
  sync even without the lyrics view open, and search song grouping handles
  video-only groups, empty track IDs and redraws correctly (#203).
- Removed leftover changelog, documentation, TUI hints and dead code from
  the retired built-in QQ Music, Kugou and Bilibili sources (#204).
- Play plugin audio through Fake-IP proxies and show the reason in playback details when an audio address is blocked.
- Plugin music sources stay available when switching apps or waking the
  computer. On phones, you can switch to another app to scan a login QR
  code and return to finish signing in (#301).
- Trim trailing AAC padding when an M4A edit ends inside the last packet.
- Playing or skipping to another track while another app's audio is active keeps the chosen track playing instead of pausing it again for the same interruption.
- 修复 B 站「歌名【主播名】」视频搜不到歌词的问题。翻唱片段与候选歌曲时长相差较大时，只显示歌词文本。
- 修复部分插件的独立 MP4 音轨因服务器标注为 video/mp4 而无法起播的问题。
- Keep desktop pages and recommendation covers visible when pausing,
  skipping tracks, changing play modes or editing the queue.
- Recently played and Your mixes now follow the app language on Home and
  in Edit home.
- 手动滚动歌词后，拖动进度条或用键盘跳转会立即恢复同步歌词跟随。
- Keep word-by-word lyrics in sync when changing playback speed between progress updates, including with Reduce Motion enabled (#110).
- 播放页右侧的歌词工具随鼠标移动重新出现，悬停操作时保持可见。翻译失败时，重试提示会避开顶部工具栏。
- 自动识别音源插件未标注语种的歌词，避免将中文歌词误当作未知语种再翻译成中文。
- Marketplace cards show the installed plugin or theme version beside
  the author and offer an update only for a newer release.
- Marketplace cards in the same row line up along the bottom, including
  their buttons, even when permissions wrap or a card shows an account.
- Keep Now Playing open when restoring a minimized window. Back and Forward
  restore scroll positions, search filters, tabs and the player queue.
- The Now Playing background fades smoothly from top to bottom without
  horizontal stripes over the blurred cover (#110).
- 修复桌面端更换或刷新歌词后，仍显示上一版译文或罗马音的问题。
- Keep the output device menu above the Linux player bar so releasing the opening click cannot select a device by accident.
- 手机音乐库切换分类时保留标签栏和各列表的滚动位置。喜欢和歌单直接显示已登录插件的内容，清空收藏也会留在当前分类。
- 手机多选时点歌名或封面只切换选择，取消最后一项不再误播放。
- Keep playback controls close to their final position when opening Now Playing from the player bar in tall windows.
- Keep cached playlist covers visible while switching tracks.
- Sign in to YouTube Music and manage Spotify, Navidrome, Jellyfin and WebDAV accounts directly from their plugin cards without leaving the marketplace or installed plugins.
- Show which source could not load its account, liked songs or playlists
  in Library. Retry that source without reloading the others.
- A busy music plugin now has its own limits on concurrent requests, timers and response sizes. Plugin diagnostics distinguish resource limits from service failures.
- MixYun stops a plugin that gets stuck or fills its callback queue.
  Disabling or updating a plugin discards queued callbacks and prevents
  old errors from marking its replacement as failed.
- Switching accounts or disabling a music source now discards pending playlist, search suggestion, lyrics and playback results from the previous session.
- Music source diagnostics now count responses rejected by the player, including unusable stream addresses and invalid playlist pages.
- 修复连续切歌时已跳过的封面突然出现在播放页背景中，以及封面加载失败后仍显示上一首背景的问题。
- Expand or collapse the sidebar without switching pages. The folded sidebar now has a Your mixes menu for opening playlists, liked songs and downloads or creating a mix.
- The tray menu, tooltip and paused window title follow the app language
  when you switch between English and Simplified Chinese.
- Keep the floating player bar’s volume knob in sync with the pointer while dragging.
- Prevent blank windows and stale lyrics when switching workspaces on NVIDIA-only Wayland desktops.

## [0.9.1] - 2026-12-11

### Added

- `mixyun-tui`: a terminal interface for MixYun built from the same Go core, library, credentials, and lyrics sources without MyGo or a GPU, with remote-control attachment when the desktop app is running, NetEase QR sign-in in half-block characters, synced word-by-word lyrics, and Linux MPRIS support (#66, #105).
- Roam cards now show blurred representative artwork backgrounds (#103).
- One-click sync of a NetEase Cloud Music playlist into MixYun's Liked songs, and following NetEase and Navidrome artists in your MixYun library (#99).
- Configurable haptic feedback toggle in Settings › Appearance on phones (#99).
- Horizontal drag-and-flick switching with a sliding active pill indicator on the phone bottom navigation bar (#102).

### Changed

- On phones, merged the More tab into Settings (Home, Roam, Library, Settings), drew themed frosted popover menus, replaced scheduled dark mode text inputs with a scroll wheel picker, laid out theme cards two per row, and smoothed lyrics sheet swiping and progressive blur (#99).
- On phones, hid the bouncing ball in full-screen lyrics and animated full-screen stage opening and closing with spring transitions (#100).
- Restricted drag-to-reorder on lyrics sources and Home rows to their left grip handles so swiping over text scrolls cleanly on touch screens (#102).

### Fixed

- Desktop updates now use MixYun's own signing key, and fall back to
  offering the manual download with a plain explanation when a release
  has no update manifest for the current platform; copies up to v0.9.0
  need one manual download, after which updates install themselves (#98, #104).
- On phones, exporting covers now uses the system save dialog (`Dialog.SaveCopy`) with fallback artwork when NetEase's unparameterized URL fails (#101).

## [0.9.0] - 2026-12-09

### Added

- Sync between computers through a private GitHub repository of yours:
  Settings › General › Sync keeps the library, the settings, the history,
  podcast places, the queue and add-ons in step, merging what each
  computer changed, as MixYun starts, a few seconds after a change, and as
  it quits. The welcome guide offers it second, so that a new computer
  takes the others' settings before the steps after. The token stays in
  the system's credential store (#62).
- An Android build, ported from MixMusic's phone support: CI builds an APK
  for phones (arm64) and the emulator, which plays through the phone's own
  speaker or headphones. Music plays on with the screen locked and in
  other apps, and the lock screen, the notification, headphones and
  Bluetooth control it; a phone call pauses it, and unplugged headphones
  too. MixYun saves the queue and the settings as it goes to the
  background, and comes back to the page it showed if Android ended it
  there. The phone layout comes next: for now the window is the
  computer's (#63).
- Each release has APKs for Android 8 and later, signed with MixYun's own
  key, so that the next one installs over it: `mixmusic-<version>-android.apk`
  for every chip, its libraries compressed, about 70 MB, and the smaller
  `-arm64-v8a.apk`, `-armeabi-v7a.apk` and `-x86_64.apk` of one chip each.
  Android knows MixYun as `app.mixyun`. Settings › About says when a new
  version is out, and offers the APK of the phone's own chip, which
  installs over this copy. The launcher's icon is MixYun's rings, fitted to
  the launcher's shape, on black while MixYun starts, and the playback
  notification's small icon is its mark in one colour (#63).
- On an Android phone, a small tick plays under the finger as a track is
  liked or a row of the queue moves (#63).
- On an Android phone, the full-screen lyrics turn with the phone on its
  side, for longer lines across the screen; closed, MixYun is upright again
  (#63).
- On an Android phone, NetEase Cloud Music signs in with the NetEase Cloud
  Music app on it: MixYun opens the app to confirm, with no QR code to
  scan from the same screen. The QR sign-in option is still available on
  phones, and the desktop sign-in page also takes a phone number and a
  code (#63).
- On an Android phone, Data saver on mobile data, in Settings › Playback,
  plays songs and music videos at data saver's quality over mobile data,
  whatever Quality says; NetEase Cloud Music drops one step, from lossless
  to 320 kbit/s (#63).
- On an Android phone, downloads wait for Wi-Fi unless Download on mobile
  data, in Settings › Storage, lets them go on (#63).
- On phones, and in windows as narrow, MixYun shows its pages across the
  whole screen, with tabs for Home, Roam, Library and More, icons alone,
  in a pill that floats over the foot, and the player bar in another
  above it, which opens now playing. Pages slide in under the system's
  bar, which leads back. Settings gather their sections on five pages,
  leaving out what a phone has no use for, as the zoom, the density and
  the sidebar, and their settings sit in cards (#63).
- The phone's Home has the search box at its top, over its shortcuts in a
  list. Search puts its filters and sort in one row, and Library shows its
  sections as tiles, two across. Their icons are the sidebar's, bare (#63).
- On phones, the floating bars can be frosted glass, a plain blur of the
  page under them (#63).
- Tapping the phone player bar opens the now playing sheet with the cover
  and controls, MixYun's lyrics, and the queue (#63).
- On phones, tapping a track plays it, holding opens its menu, and pulling
  a page refreshes it (#63).
- On phones, MixYun drops off-screen artwork, GIF frames and cached calls
  when memory runs short, and turns off blur and phosphor glow (#63).
- Settings › About can record slow frames and copy recent timing logs,
  including whether the floating bars were frosted (#63).
- On an Android phone, MixYun plays the songs in the phone's Music folder,
  once you allow it: Library › On this device shows them (#63).
- On an Android phone, Share opens the system's share sheet with the link,
  or with the image of a song, an album, a playlist, the lyrics' lines or a
  recap (#63).
- On an Android phone, signing in to Spotify with your Client ID opens
  Spotify's page in a window of MixYun, which closes once you agree, rather
  than in the browser (#63).
- On Android, YouTube Music's tracks play through YouTube's player API,
  with no yt-dlp, and so do Spotify tracks played from their YouTube
  Music recording. A track only yt-dlp finds, as one made for children,
  says it can't play there yet, a download of one says it can't download
  there yet, and Settings and Home offer no yt-dlp, 5.1 surround or audio
  as your account. Ported from MixMusic (#63).
- On an Android phone, a finger swipes a song's row to like it, or to play
  it next or add it to the queue (#63).
- On Android phones, the picture of music videos and albums' moving covers
  play in the now playing sheet, in place of the cover (#63).

### Changed

- On phones, a tab's page has no bar or heading over it, as the tabs at
  the foot name it, and a page reached from it shows the way back in a
  row of its own, in the page's colours, rather than Android's toolbar.
  Settings leave out the keyboard's shortcuts, the sidebar's icons and
  the colours from a file, which are a computer's, and show no
  explanation under each setting: only a value, as the cache's size or
  the version (#63).
- Full-screen lyrics and Now Playing reuse a small blurred cover for their
  background, reducing the work needed to draw each frame (#64).
- Full-screen lyrics and Now Playing reuse the blur on lines waiting to
  be sung. Full-screen lyrics also draw the dark backdrop in fewer passes
  and stop drawing the covered page once the entrance finishes (#64).
- Long YouTube streams use less memory during playback by buffering to a
  temporary file when the audio cache is enabled (#64).
- On phones, the search box over Home and the search's page floats over
  the page, frosted as the bars at the foot are, so the page shows under
  it and around it, rather than in a strip of the window's ground. The
  player bar and the tabs float over the page with the frosted glass off
  too, rather than sitting in a strip of their own, and the last item
  still scrolls clear of them (#88, #63).
- Android Appearance puts the theme previews and choices on a Themes page
  and hides the Layout section. Fresh Android installs follow the system,
  and scheduled dark mode can use a daily start and end time (#89).
- On Android, the search bar slides away as you scroll down through results
  and returns when you scroll back up. It stays visible while you edit the query (#90).
- On Android, the More tab puts Stats, Marketplace and Settings just above
  the player controls so they are easier to reach with one hand (#91).
- The floating lyrics have no frame: no glass, shadow or ground, only the
  lyrics, white on a dark edge, over the desktop. A ground shows under the
  pointer, with the transport, to drag and resize the window by.
- In a wide window, the search box of Settings sits over the list of
  sections, as wide as it, and the two stay where they are while a section
  scrolls.

### Removed

- Linux has no floating lyrics: neither the player bar's button nor the
  tray's items open them, as each window manager shows a clear window on
  top its own way.

### Fixed

- A song on this computer shows the lyrics its file holds, or a .lrc file
  of its name beside it, rather than "No lyrics found for this track.":
  at once, offline too, and when its file names no artist. MixYun reads
  the lyrics tags of MP3, WAV, FLAC, Ogg, Opus and M4A files, timed ones
  too, and lights word by word the LRC whose words are timed. Synced
  lyrics of the file show without asking the sources; plain ones give way
  only to synced lyrics from them, and stay offline. The line under the
  lyrics names the file. Ported from MixMusic (#63).
- On Android, a page pulled past its top or its end bounces, as on
  iPhones, rather than stretching: the stretch took the phone's GPU up to
  half a second a frame (#63).
- On a phone, Settings › Content offers Spotify tracks the two ways a
  phone plays them, on Spotify Connect and from YouTube Music, without a
  computer's third, turned off with a computer's reason that named
  WebKitGTK on Android (#63).

## [0.8.0] - 2026-12-06

### Added

- A new install opens on a welcome guide: the language, the theme and the
  layout, the accounts, the language lyrics translate to, and how MixYun
  starts and closes, in five steps with Back, Next and Skip. It opens
  again from Settings › General and the command palette (#5).
- Settings › Sources turns off the music sources you don't use: a source
  off leaves Home, unfetched, Search, the library, the pivots and Accounts,
  and keeps its account signed in. The welcome guide has a step for them,
  Home keeps the pivot chosen last, and Settings › Appearance › Sidebar
  hides Explore, Roam, Stats or Marketplace (#6).
- Settings › General › Backup exports your settings, library, play log,
  queue and add-ons to one file, and imports it on another computer.
  Sign-ins aren't in it (#7).
- Pages, the side panel and the full-screen lyrics move as one: pages
  fade, detail pages slide in from the side, the panel opens on a spring.
  Reduced motion keeps only the fades (#15).
- Track info's Playing line names the device the engine plays on and its
  rate, and a new Processing row tells what the engine does to the track:
  equalizer, speed, and a surround mix down to stereo (#20).
- Local files play into one another without a gap, sample for sample,
  while Crossfade is off (#21).
- Settings › Audio › Equalizer imports a headphone correction from a
  ParametricEQ.txt, as AutoEq and Equalizer APO write it, draws the curve
  and offers to turn it down when its peak clips (#22).
- Local files can play by their ReplayGain tags, by track or by album,
  without clipping their peak: Settings › Audio › Output (#23).
- Opening a .cue sheet plays the tracks of its FLAC, one into the next
  without a gap, with the sheet's titles (#24).
- Navidrome: connect a personal server in Settings › Accounts, and browse
  and play its albums and artists in the original quality (#25).
- On macOS, with an output device chosen, a FLAC can play at its own
  sample rate, with no resampling: Settings › Audio › Output (#26).
- Home asks NetEase again by itself once what it shows is an hour old,
  so MixYun left open overnight shows today's 每日推荐 and 推荐歌单.
  What showed stays until the answer comes, and if the answer fails
  (#31).
- Skip the parts SponsorBlock marks, in Settings › Playback › Skip parts
  of videos, off at first, passes over the intros, sponsor reads and
  parts without music of music videos, uploads and episodes, as
  SponsorBlock's community marks them, with a box for each of its 9
  kinds: Non-music parts, Sponsor and Self-promotion are ticked at
  first. A part at the start is passed over with no gap, a toast tells
  of each one skipped, with undo, and every seek bar marks them, in a
  colour for each kind, with the highlight, which Jump to the highlight
  plays from. Skipped parts count for nothing in plays and Last.fm
  scrobbles. Only the first 4 characters of a hash of each video's ID go
  to SponsorBlock, whose data is under CC BY-NC-SA 4.0 (#548).
- Listen with friends: start a room in the cast button's menu, or in
  Settings › Desktop, and friends on the same network join it with its
  6-character code or its invite link, see who hosts, what plays and
  how many listen, and hear what you play, in step, on their own
  computers, within about 50 ms. The code is never sent; 5 wrong ones
  make a computer wait a minute, and 30 in a minute the whole room. The
  host removes or blocks a guest, and New code shuts out one that comes
  back under a new name; a guest that drops off comes back by itself,
  and gets its own queue back as it leaves. Your audio is never sent:
  each computer plays the same track from where it can (#561).
- Friends outside your network join your room: turn on Let friends
  outside this network join on its page, and MixYun asks your router
  to forward the room's port by UPnP, NAT-PMP or PCP, and the invite
  link carries your router's address, your IPv6 address, or one you type
  for invites, as a VPN's. There is no server: friends reach your
  computer directly. The page says what was set up, or why it can't be,
  as behind your provider's router; a web link opens the room for chat
  apps that don't open mixmusic:// links. Join a room takes a link, or
  an address and a code, and a guest that drops off tries to come back
  for 15 minutes (#562).
- A music video's lyrics that are its song's, from LRCLIB, keep time with
  the video: MixYun compares the two recordings' audio on your
  computer, finds where the song starts in the video, and moves the
  lines there, so a video that opens with a scene gets its lyrics in
  time, and one longer only by its outro keeps them synced. The first
  play says "Timing these lyrics to the video…" for a few seconds, then
  the lyrics switch in place, with a note such as "Timed to this video
  (+29.1 s)", remembered for 180 days. Settings › Lyrics turns Time lyrics to music videos off (#565).
- Settings › Lyrics lists the lyrics sources, a row each with
  a switch and what the source gets. Drag a row, or press Alt+Up and
  Alt+Down on it, to change the order MixYun asks them in, switch off
  a source it should never ask, and reset to default to put them back.
  Prefer word-by-word lyrics has lyrics timed word by word from a lower
  source win over lyrics timed line by line from a higher one. Of two
  sources with plain lyrics, the longer now wins, and No lyrics found
  offers try again whenever a source couldn't be reached (#566).
- YouTube captions, a new lyrics source, last by default, shows the
  timed captions of the video that plays, for live versions and uploads
  no lyrics service has, never those YouTube makes from speech. Caption
  language chooses their language. A podcast episode of YouTube Music
  shows its captions under its details as a timed transcript (#566).
- LRCLIB's lyrics light word by word where LRCLIB has their words timed
  (#566).
- Scrobble to ListenBrainz, or to a server of your own that speaks its
  API, such as Maloja, beside Last.fm or without it: Settings › Accounts
  › ListenBrainz takes your user token and, optionally, the server, whose
  plain http address works on your local network alone, with a warning
  that the token travels unencrypted. Listens count by Last.fm's rules,
  wait while the server can't be reached or refuses the token, and go up
  to 1,000 at a time. Send likes as loves, off at first, sends your likes
  to Last.fm and to ListenBrainz as loves (#568).
- Moving covers: with Show moving covers on, in Settings › Content or
  the command palette, a GIF cover moves in the now playing page's
  sleeve, pausing with the music, and in the head of a mix's page.
  Change cover… takes a GIF, kept as its centre square of at most 600
  pixels beside a still of its first frame, which tiles show. A GIF a
  music file holds, or a cover.gif beside it, moves too. Elsewhere, while
  your system asks for less motion, and for a GIF over 24 MB decoded,
  the still shows. Albums' own looping clips wait for a source of them
  (#569).
- Play, pause and skip from a Stream Deck key, a keyboard macro or a
  script, with no window coming forward: the links mixmusic://toggle,
  play, pause, next, previous, mute, shuffle, repeat, volume-up and
  volume-down, or the flags of the same names given to MixYun's
  program, as `MixYun --next`. The volume turns by 5%, as the global
  shortcuts turn it. With no MixYun running, a flag says "MixYun
  isn't running" and ends with status 1, rather than start it. Starting
  MixYun again with no flag, or with the link of a page or a track,
  still shows its window (#590).
- A shelf of songs on Home and Explore has Play
  and Shuffle buttons in its title row, before its scroll arrows. Play
  queues the songs of the shelf in the order shown, and Shuffle queues
  them with shuffle on, as a playlist page's buttons do. A shelf that
  mixes in albums or playlists plays only its songs (#629).
- The search page has a Sort by select beside the services. Most played
  puts the songs, videos and playlists with the most plays or views
  first, with Spotify's and NetEase Cloud Music's results, which have no
  counts, after YouTube Music's, and Newest puts the newest albums first on the Albums pivot
  (#630).
- A track in Up next has Play next in its menu, which moves it right after
the track playing, in the queue and in the mini player's panel. A radio
track moved so counts as one you added. The docs now say where Add to
queue puts a track during an album or a playlist (#631).
- Full-screen lyrics: the lyrics of what plays over its cover, blurred and
  darkened, with the buttons of the player at the left of the cover and the
  covers of the next tracks in the queue at the right, which a click plays.
  A style (Spotlight, Glow, Focus, Simple, Bold or Calm), the size of the
  text and a ball that hops from word to word over the line sung, touching
  its letters, and flies to the next line in a motion of your choice (a
  mix, hop, boomerang, loop, dive or ricochet), for lyrics timed word by
  word, are set in Settings › Lyrics ›
  Lyrics style, with a small preview. The lyrics glide up to each line as it is
  sung. Open them with the full-screen button of the lyrics panel or of
  the now playing page, with Ctrl+Shift+F (⇧⌘F on macOS), or from
  Settings (#688).
- The search page offers YouTube itself as a scope, beside NetEase Cloud
  Music, Spotify and YouTube Music: what the music catalog doesn't have, as tutorials,
  vlogs and live streams. Its results are videos, and their audio plays
  through the same stream finder as a song's, so nothing more is needed
  to hear them (#690).
- Listen with friends: guests add songs to the room from a song's menu,
  which the host adds at once, accepts first, as at first, or takes none
  of, as YouTube Music or Spotify tell them; the host lets guests play,
  pause and skip, and lets in each friend who joins, if they choose; and
  Make host moves the room to a guest's computer, once its user agrees,
  if the others can reach it. The host checks each of these itself. A
  crossfade on the host waits for the guests as a track change does, a
  guest's SponsorBlock skips rest in a room as its crossfade does, and a
  room started before macOS lets MixYun use the local network is found
  once it may (#734).
- On the now playing page, the cover of what plays fills the whole
  window, blurred to a wash of its colours, under the rail, the top bar
  and the player bar. Settings › Appearance turns it off and sets how
  strong a veil lies over it.
- Lyrics without a translation of their own can be translated by a
  language model of your choice: Settings › Lyrics › Translate with picks Unison, a preset (OpenAI, OpenRouter, Gemini, DeepSeek,
  Groq, Mistral, xAI, Together AI, NVIDIA NIM, Ollama, LM Studio) or any
  server that speaks OpenAI's chat completions, with a model and an API
  key, which is kept in the system's credential store.
- On Windows, the taskbar's lyrics show the line's translation under it,
  in place of the next line, for lyrics of a language you translate.
- On Windows, the cover of the taskbar's lyrics shows a button that
  expands under the pointer: a click opens a player above the taskbar,
  with the cover, the title, the artists and the service, previous, play
  or pause and next, and the progress, which seeks. It closes as you
  click elsewhere, on Escape, or on the cover again.

### Changed

- A lyric line partly in the language it's translated to keeps those words
  as written, and the language model translates only the rest (#14).
- Waiting Last.fm scrobbles go out once the network comes back, and
  after a failed send on a timer of 15 seconds that doubles up to every
  5 minutes, not only when a track starts. A batch Last.fm rejects goes
  again in halves, so that only the scrobble at fault is dropped, a line
  under Scrobbling as says how many wait, and Last.fm hears MixYun's
  version (#568).
- An artist's tile has a shuffle button like the playlists' play button,
  and its menu has Play and Shuffle, which play all of the artist's
  songs. AI assistants that play an artist now play all their songs, not
  only their top tracks, and Spotify's artist page has Shuffle too
  (#572).
- The mini player's progress line waves too with Wavy progress bar on: it
moves while the track plays, lies flat when it pauses, and holds still
when the computer asks for less motion, as the seek bar does (#632).
- Explore is back in the sidebar, and Even loudness, Skip songs made with
  AI and yt-dlp's tools are back in Settings, as YouTube Music stays
  beside NetEase Cloud Music.
- In the floating lyrics window, the next line grows out of where it showed,
  under the line sung, into that line's place, as the line sung rises out,
  by transforms alone, rather than the two lines leaving and coming back
  together. The floating window's button in the player bar loses Open the
  mini player from its menu; the mini player still opens with Ctrl M (⌘ M),
  the command palette and the tray.
- In Chinese, macOS names the app 混云 and asks for the local network and
  the audio of Spotify in Chinese, and Settings › About names the projects
  of its licenses, and Appearance the built-in themes' options, in Chinese.
- On a MacBook, the lyrics in the player around the notch glide to the next
  line: the lines scroll up, and the line sung grows and brightens as the
  others dim, rather than jump.
- On the now playing page, the lyrics' choices are a column of buttons at
  their side, which leaves the lyrics the room above them: synced or plain,
  translated, in Latin letters (under each line or in its place from its
  menu), and share. The lyrics there show no scrollbar, and the player bar
  has no ground of its own: the cover's backdrop shows through it.
- Settings has twelve sections, by topic: General, Appearance, Playback,
  Audio, Lyrics, Content, Accounts, Storage, Desktop, Plugins, Shortcuts
  and About. In a wide window they're listed at the page's left. What few
  change, as the volume curve, the Windows Firewall, the settings file and
  memory use, folds under **Advanced** at the foot of its section; the
  search still finds it, and opens the fold (#5).
- In full-screen lyrics, the strip of covers at the right shows the track
  playing, ringed, a third of the way down, with what played before it
  above and what comes next below it. When the track changes, the covers
  slide to their new places, and still change at once when the computer
  asks for less motion (#4).
- On Windows, the taskbar's lyrics glide to the next line: the lines rise
  a row and fade between them, rather than jump. A line timed word by
  word lights up word by word as it is sung, as the lyrics do.
- The now playing page's visualizer draws at 60 frames a second rather
  than at the display's rate, 120 on ProMotion displays, and only while
  MixYun hears what plays, for less power.
- The visualizer's bars keep to the cover's rounded corners.
- On Windows, the window has no title bar of its own: the page fills it,
  under the cover's backdrop too, and minimize, maximize and close sit
  over its top right, as on Windows 11, with its snap layouts. The top bar
  and the sidebar drag the window, and a double click on them maximizes
  it. Full-screen lyrics keep a strip at the top that drags the window,
  and their close button comes below the window's buttons.

### Fixed

- Settings › Accounts shows the YouTube Music sign-in again, beside
  NetEase Cloud Music's (#5).
- The list of Settings sections stays in view while a long section
  scrolls (#27).
- A NetEase song marked pure music shows as instrumental, not as having
  no lyrics (#28).
- The volume slider in the player bar keeps its width as the window
  narrows or the bar fills up; the title of what plays trims first (#30).
- Each NetEase Roam › My Likes plays a different mix, rather than
  starting with the same songs every time (#48).
- Saving a Spotify playlist to your library, or taking it out, works with
  a Client ID made since February 2026, which Spotify gives no route for
  it but the library's own. One made before still works (#536).
- Pairing for remote control ends the same way on both computers. When
  the computer controlled took more than 6 seconds to keep the pairing,
  as on a slow or busy disk, it said Paired while the other said it
  stopped answering and kept nothing. The other now waits 30 seconds
  more, and a pairing that doesn't finish is dropped on both: the
  computer controlled says it didn't finish, and the other that it
  couldn't keep the pairing, rather than that it may be asleep (#537).
- A YouTube Music artist's Play plays all their songs, the list that
  Top songs links to, rather than the five or so on the page, and a new
  Shuffle shuffles them, in the head and the top bar. The first hundred
  start at once and the rest join the queue as they load. Show all,
  beside Top songs, opens the list. An artist of the music on this
  computer gets Shuffle too (#543).
- Stats, Your year and the Plays sort count every play, rather than your
  last 1,000: All time said "You played 1,000 tracks" and never more, and
  a year's recap held only its last months. MixYun keeps each play in
  `plays.jsonl` in your data folder, about 1 MB a year at 10 plays a
  day, and fills it once from the last 1,000 plays of the history. Clear
  history empties it too (#545).
- With Crossfade on, a next track whose audio comes late no longer jumps
  in loud: the one playing keeps its volume until that audio is there,
  and the next fades in from silence then, or starts at full volume with
  under half a second of the one before left. A pause during a fade,
  however long, no longer drops the track fading out (#549).
- Scrobbles are no longer lost when Last.fm stops accepting MixYun's
  connection. Plays heard meanwhile wait with the earlier ones, Settings
  › Accounts › Last.fm offers "connect again" in place, which sends them
  all, and, if another Last.fm user approves, asks whether to send them
  to that profile or drop them. Disconnecting says how many scrobbles it
  drops (#567).
- A long Spotify playlist goes on loading when Spotify asks MixYun to
  wait: the page waits as long as Spotify asks, up to a minute, says
  "Spotify asked MixYun to wait" with how many tracks came, and reads
  the rest by itself, rather than stopping partway with Try again (#570).
- Play on a Spotify artist's page plays all of their songs, read from
  every album and single, not the ten of their top songs. Sound starts
  with the first release and the others join the queue as they are read
  (#571).
- Library › Spotify shows all of your Spotify playlists, saved albums,
  followed artists and saved podcasts, rather than the first 200, or 50
  albums, and so do Library › Artists, Library › Podcasts, Add to
  Spotify playlist and Add a shelf. A page that fails is tried again; a
  list that still came in part shows what came, says "Showing 200 of 250
  playlists" with Try again, and no longer has new releases forget the
  artists it missed. Home's Spotify playlists shelf shows the first 50,
  so that Home doesn't wait (#574).
- The Sleep Timer plugin's "at the end of this track" pauses the music as
  the track ends, before a crossfade or the next track starts, instead
  of letting the next track play on. It also stops on Repeat: one, and
  at the end of the queue, and a press of Next no longer counts as the
  end. A timed pause that falls while a track loads is sent again until
  the music stops, and the volume comes back after it. The page has its
  45-minute tile, and "The sleep timer stops in 30:00." reads right
  (#584).
- Library › YouTube Music shows all of your YouTube Music playlists,
  albums, artists, songs and saved podcasts, up to some 24,000 of each,
  rather than about the first 1,000, and so do Library › Artists,
  Library › Podcasts, Add to YouTube Music playlist and Add a shelf. A
  page that fails is tried again; a list that still came in part shows
  what came, says "Showing the first 1,200 songs" with Try again, and
  no longer has new releases forget the artists it missed. The menu of
  a song a partial Songs list lacks asks YouTube Music whether you keep
  it, so a song saved long ago offers Remove from library (#586).
- After LRCLIB, Better Lyrics or Unison answers "Too Many Requests",
  MixYun leaves it alone for as long as it asks (with a little more),
  instead of asking again at once for the next track or on try again; the
  other sources answer meanwhile. LRCLIB's cached lookup is tried only
  after a server error (#619).
- The number above an equalizer band or the preamp shows its half
  decibels: +0.5, -0.5, +1.5 and +2.5 dB, where +1.5 and +2.5 both read
  +2 and a half step near zero read +0. Whole values read as before
  (#620).
- Data saver and the 5.1 mix play a video's original audio when yt-dlp
  finds the stream, as they do on the other routes: yt-dlp ranked the
  tracks of a dubbed video by quality alone, so data saver could play a
  dub, or an audio description (#621).
- Searching the settings for "phone" no longer finds Remote control,
  which phones can't use (#622).
- Quitting MixYun stops its plugins: the function a plugin returns to
  run when it stops runs at every quit too, as it does when the plugin is
  turned off, and what it keeps with `api.storage` then is saved. MixYun
  waits 3 seconds at most for all of them, so a plugin can't hold up the
  quit (#623).
- A small bright mark on a black or grey cover no longer sets the
  accent: a colour has to cover more than 1% of the cover, and the
  cover's own grey stays otherwise. Pure colours such as `#ff0000` now
  count, where they used to be skipped as near white (#624).
- A playlist says why its count is above its rows: once all of it is
  read, a muted line under the header tells how many of its items can't
  play here, as Spotify's local files, podcast episodes and removed
  tracks, and how many explicit songs Hide explicit content leaves out,
  so the count and the list agree. The Long playlists section of the
  library page says what the line means (#625).
- A YouTube Music playlist sorted by Top voted loads all its songs, up
  to 20,000, rather than stopping at its first 100 or so under a header
  that counted them all: Play, Shuffle, the download and a copy into a
  mix take every one (#626).
- A YouTube Music playlist that loads far fewer songs than its header
  counts says so under the header, with Try again, rather than looking
  complete: "Only 100 of this playlist's 1,527 tracks came from YouTube
  Music." A small gap stays quiet (#627).
- A downloaded song keeps its cover in the system's media controls,
  notifications and Now playing for overlays when you are offline, even
  after Clear covers emptied the artwork store: they read the cover the
  download keeps (#628).
- The hint of Settings › Accounts › YouTube Music no longer says your
session never goes to yt-dlp: with Play audio as your account on, yt-dlp
asks as your account first (#634).
- The mini player opens at its size at the zoom: at 125% the first time,
  it opened at its 100% size, and its cover became a narrow strip. With
  the zoom changed while it was closed, it opens scaled to the new one
  (#717).
- A YouTube Music song that plays shows the same length in the player
  bar and the mini player as in its row of the queue, 3:34 rather than
  3:33. Lengths are now rounded up to the whole second, as YouTube Music
  lists them (#718).
- On macOS, a computer whose remote control started before you let
  MixYun use the local network is found by the others within a minute
  of allowing it, rather than only after MixYun restarted (#725).
- A Spotify song MixYun plays itself stops as the next song starts, as
  one picked from YouTube Music. It sometimes played on beside it: when
  Spotify told of it under another name, when its play failed after
  Spotify took it and MixYun played it from YouTube Music instead, or
  when Spotify went on by itself past MixYun's queue (#745).
- On Windows, the taskbar's lyrics keep clear of its buttons: the widgets,
  Start, search and the apps' buttons, whether centred or at the left. They
  sit in the room left between them, narrower where it is short.
- On Windows, the player the taskbar's cover expands opens over the
  lyrics, wherever they sit, rather than at the screen's left end.

## [0.7.4] - 2026-11-14

### Changed

- MixMusic is MixYun now, 混云 in Chinese: the app, its windows, menus and
  words take the new name. It keeps its data folder's place, so a fresh
  name starts with fresh settings: move the MixMusic folder to MixYun to
  keep yours.

## [0.7.2] - 2026-11-14

### Changed

- The Discord status's preview shows a Spotify song while nothing plays,
  not one of YouTube Music.
- Explore leaves the sidebar, and the home page no longer asks for yt-dlp;
  Settings › Playback drops Even loudness, Skip songs made with AI and the
  tools of yt-dlp, which served YouTube Music's tracks alone.
- NetEase Cloud Music's lyrics light word by word as they are sung,
  where NetEase has them timed so: they lit a line at a time.
- The word being sung fills behind a soft edge, which fades from the
  accent to the colour of the words to come, rather than a hard cut.
- Now playing sets its lyrics semibold: light at that size read faint,
  the more so in Chinese, Japanese and Korean.
- Songs of NetEase Cloud Music download, as the MP3 or FLAC files they
  come as, and Spotify tracks download again, through their recording
  there: nothing but YouTube Music's audio did.
- A song of NetEase Cloud Music the offline cache holds plays without
  the network: it was looked for under another name.
- NetEase Cloud Music plays in the quality Settings › Quality asks for:
  lossless FLAC at best, where the account may have it, and 128 kbit/s
  MP3 to save data. It played 320 kbit/s MP3 whatever the setting said.
  Track info names the file, MP3 or FLAC.
- The search box suggests again as you type: NetEase Cloud Music's
  searches, and the songs, artists, albums and playlists it finds
  first. It showed the recent searches alone.
- Lyrics of NetEase Cloud Music translate into Chinese with NetEase's
  own translation, where it has one: its listeners wrote it for the
  song, line by line. Unison's translates the others, as before.
- Now playing's lyrics fill the window's height beside the cover, and
  the cover and the lyrics grow with a bigger window: they kept 420
  pixels however big it was. In a narrow window the cover and the
  lyrics stay side by side longer, and stacked, the cover leaves the
  lyrics room.
- Home's tiles, an album or playlist's cover and Stats' day chart grow
  with a big window, and a narrow pane gives a track's title the album
  column's room.
- Now playing no longer scrolls: it fits the window, and only its lyrics
  scroll. The song's title is smaller, and the songs related to it no
  longer show under the page.
- Roam goes on where its queue runs out, with more songs of the tag, or
  after what you like, while autoplay is on: the radio of its last song
  followed it.
- Roam has a tile for what you like, once you signed in to NetEase Cloud
  Music: it plays your liked songs and ones like them, as NetEase's
  心动模式 picks them, rather than the hottest playlists of a tag.
- Stats name each ring of the mix in a key under it, with its count:
  the counts sat in the rings, unnamed, and ran into each other when
  one service had few plays.

### Fixed

- Discord's status names NetEase Cloud Music for its songs, in {service}
  and on the Listen button, which opens the song there.
- Signing in to NetEase Cloud Music again works once its session ends:
  the sign-in no longer finds the dead session and fails on it.
- MixMusic no longer thinks it is offline where YouTube and Spotify are
  blocked but NetEase Cloud Music answers.
- The status bar lyrics button stays in the player bar however narrow
  the window is: it was their only switch, and it went first when room
  ran out. The output device button makes room for it now.

## [0.7.1] - 2026-11-13

### Changed

- Now playing gives its lyrics more room: the song's artist and album
  show under its cover, the transport is the player bar's alone, and
  Share lines is a quiet link at the end of the lyrics' switches.

### Fixed

- On Windows, status bar lyrics show in the taskbar: their window stayed
  out of sight there, unmoved and drawing nothing. They show at its left
  end now, the cover, then the line sung now over the next one, dimmer.

## [0.7.0] - 2026-11-13

Status bar lyrics show the line sung now in the menu bar or the taskbar,
stats gain a heatmap, languages and genres, and synced lyrics glide as
Apple Music's do.

### Added

- Export cover…, in the menu of a song, saves its cover as a PNG at the
  largest size its service gives.
- Stats show a year of listening as a heatmap, a square for each day as
  GitHub shows contributions, and plays by language and by genre: a
  NetEase Cloud Music song's as its 音乐百科 tells them, which MixMusic
  reads once it played, while signed in; other songs' language as the
  letters of their title tell it.
- Status bar lyrics: the line sung now shows in the menu bar on macOS, and
  in the taskbar on Windows, left of the notification area, turned on from
  the player bar's button.

### Changed

- Settings › About links to this fork, and to the original project it
  credits; updates and problem reports go to the fork's GitHub.
- **Synced lyrics move as Apple Music's do:** they glide to the line sung
  now rather than jump, lines fade between their colours, the line sung now
  grows a little, and on the now playing page the lines around it blur the
  farther they are, until you scroll them.
- The app says NetEase Cloud Music (网易云音乐) where it said YouTube Music:
  search, the player bar, playback, the equalizer, the library and stats.

### Fixed

- Stats count the plays of NetEase Cloud Music songs, which showed as 0,
  and top artists show their pictures.

## [0.6.0] - 2026-11-13

NetEase Cloud Music (网易云音乐) takes YouTube Music's place, and Roam
(漫游), in the sidebar, plays it by era, language or genre. MixMusic
speaks Simplified Chinese.

### Added

- NetEase Cloud Music (网易云音乐) takes YouTube Music's place: search,
  Home's daily picks, playlists and charts, albums, artists, radio, lyrics
  and playback come from it. Settings › Accounts signs in with the QR code
  of its sign-in page, scanned with the NetEase Cloud Music app, and
  Library › 网易云音乐 shows your playlists and liked songs.
- Roam (漫游), in the sidebar, plays NetEase Cloud Music by era, language or
  genre: a tile shuffles up to 100 songs from three of the tag's hottest
  playlists.
- MixMusic speaks Simplified Chinese: Settings › Appearance › Language
  chooses English or 简体中文, and a computer in Chinese starts in it. Every
  page is translated, from Home, Search and the library to the lyrics, the
  queue, the mini player and the command palette, and dates follow the
  language too.

### Fixed

- A search lists only the Spotify playlists MixMusic can open: Spotify
  shows apps the tracks of the playlists you own or collaborate on only,
  and those of others failed with an error. One you follow shows its
  name, cover and owner, with Save and a way to play it on Spotify; its
  tile no longer offers Play or Download, nor Home a shelf of it, which
  failed the same way. Spotify's own playlists, as a Daily Mix, which
  Spotify shows apps nothing of, open the same way rather than with
  "Resource not found" (#530).
- On macOS, an update no longer has the Keychain ask again whether
  MixMusic may use your sign-ins, as Spotify's: every release is signed
  with the same certificate, by which the Keychain knows an update for
  the app it replaces. The update to this version asks one last time
  (#532).

## [0.5.11] - 2026-11-13

Control MixMusic on another computer of your network, and let AI
assistants control it over MCP (#353, #477). Edit the tags of the music
on this computer, export tracks to a folder, and select several tracks
at once (#339, #341). Choose the output device (#343), see what a track
is and how it plays in Track info (#342), and share songs, albums and
lyrics as image cards (#356). Collaborate on playlists on YouTube Music
and Spotify (#355), arrange Home (#346), and look back at your year in
Stats (#354). The mini player has a panel for the queue, the lyrics and
the devices (#371). Sign in to YouTube Music through Firefox or Zen
where Google refuses the window (#472), and install MixMusic on a Mac
with Homebrew (#476). Remote control no longer freezes MixMusic as it
starts (#464), and YouTube Music tracks start sooner
(#377, #378, #379). MixMusic 0.3.0 and later offer this version in
Settings › About, except the Linux x64 copies of 0.5.6, which don't
start: install it from the release page.

### Added

- Edit the tags of the music on this computer: Edit info…, in a song's
  menu, changes its title, artists, album, album artist, track and disc
  numbers, year, genre and cover; Edit album…, in an album's menu, what
  its songs share; and Move to album… files a song under another album
  of your library, or a new one. MixMusic writes ID3v2 to MP3, Vorbis
  comments to FLAC, Opus and Vorbis, and the tags of M4A files, leaving
  the audio as it was: it writes the new file beside the old one and
  renames it over it, so that a failure leaves the file as it was, and
  says why. A read-only file or folder, or a WAV file, says so first.
  The library and the queue show the new tags at once (#339).
- Copies of one song on this computer, as an MP3 and a FLAC of it, or a
  single and the album's copy, show once in Library › On this computer
  and in the search, and play the best: lossless before lossy, then the
  higher bitrate, then the higher sample rate. Files of the same title
  and artists, three seconds apart at most, are copies; Play this copy,
  in the song's menu, plays one, and "2 copies…" shows them side by
  side, to unlink one or link another by hand. Plays, likes and mixes
  follow the song, those of before too, and stay when a copy goes. The
  links are kept in the data folder, never in the files (#340).
- Export tracks to a folder, to take them to a phone or another player:
  Export…, in the menu of a track downloaded or on this computer, or
  export in the bar of the tracks selected, writes a copy of each, named
  "Artist - Title", with its title, artists, album, track number, year,
  ISRC where Spotify gives one, and cover. Downloads keep their format,
  their Opus becoming Ogg Opus, which carries tags; songs on this
  computer go as they are. A taken name gets a number, and the downloads
  stay as they were (#341).
- Select several tracks of a list: Ctrl-click (⌘-click on macOS) their
  rows, Shift-click to select a range, or Select in a track's menu, after
  which the rows show check boxes. A bar above the player bar tells how
  many are selected, selects all, and adds them to the queue or a mix, or
  downloads them, in the list's order. Escape lets them go (#341).
- Track info, in every track's menu, tells what a track is and how it
  plays: where it comes from (Spotify, YouTube Music, a download or a
  file on this computer), its format, bitrate, sample rate, bit depth,
  channels and length, the file it plays from with its size, and of a
  file on this computer its tags, with Show in Explorer or Finder. Of the
  track playing, it tells what MixMusic's audio engine plays, and how
  far Even loudness turns it down. A Spotify track that Spotify plays
  tells only that: Spotify tells MixMusic nothing of its audio (#342).
- Choose the output device MixMusic plays on, to play music on
  headphones or a DAC while calls and the system's sounds stay on the
  speakers: Output device in Settings › Playback › Sound, or the speaker
  button beside the volume, where the window has room for it. System
  default, as before, follows the device your system plays on. A device
  that goes away, as headphones you unplug, gives way to the system's
  default with a note, and MixMusic goes back to it once it's back. 5.1
  surround, the visualizer and Even loudness work on any device. Spotify
  tracks that Spotify plays itself, in MixMusic or on Spotify Connect,
  play where Spotify plays them, and a cast on the cast device (#343).
- Show what plays in the overlay of a stream: turn on Now playing for
  overlays in Settings › Desktop, and add the address it shows as a
  browser source in OBS, for a card with the cover, the title and a
  progress bar. It listens on this computer only, at a port you can
  change, takes no commands, and also tells what plays as JSON, the cover
  and Server-Sent Events, for an overlay of your own (#344).
- One tile for each album, however many versions of it Spotify or YouTube
  Music lists: an album that came out explicit and clean, and its deluxe
  or remastered editions, show as one tile on an artist's page, in the
  search and in the library, which says how many versions it has. Its
  page opens on the explicit version, and a switch under its head goes to
  the others, named as their titles name them: Explicit, Clean, Deluxe
  Edition and so on. Prefer clean versions, in Settings › Playback ›
  Explicit content, opens the clean one instead; it's kept as
  `cleanVersions` in settings.json (#345).
- Arrange Home: Edit home, at its top, lists its shelves, which you drag
  into the order you like, or move with Alt+Up and Alt+Down (⌥↑ and ⌥↓
  on macOS). Hide the ones you don't want, and bring them back from the
  hidden ones' list. Add a shelf adds one of your mixes, a playlist of
  your library on YouTube Music or Spotify, an artist's new releases,
  Most played this month or your downloads. Your shelves keep their
  places as YouTube Music and Spotify change theirs, whose new shelves
  come after yours; Reset home puts Home back as it comes. settings.json
  keeps it, as `homeShelves` (#346).
- Choose a cover for a mix: Change cover…, in the More menu of its page
  or the menu of its tile, takes a PNG, JPEG or WebP image of yours, or
  the cover of one of its songs, and Use the songs' covers goes back.
  MixMusic keeps a copy, cut to a square, in `mix-covers` in the data
  folder, and shows it wherever the mix shows its cover (#347).
- MixMusic watches your folders of music while it runs: a file you add,
  change, rename or remove in them shows in the library within a few
  seconds, without a rescan, and a folder you copy in is read once, as
  the copy settles. It hears of them as Windows, macOS and Linux tell of
  changes. A folder it can't watch, as one on a network drive, says why
  in Settings › Playback › Music on this computer, and shows what changed
  after a rescan, as before (#348).
- Sort a list of songs by Plays, the songs you played most in MixMusic
  first, as your history counts them: liked and disliked songs, mixes,
  playlists, downloads and the music on this computer. And put a mix in
  order: drag a song onto another, or press Alt+Up and Alt+Down on its
  play button (⌥↑ and ⌥↓ on macOS), and the mix keeps the new order at
  once. A playlist of yours on YouTube Music moves its songs there too
  (#349).
- Keep MixMusic's main window above your other windows: Keep on top in
  Settings › Desktop, Keep the window on top, or not in the command
  palette, and Keep on Top in macOS's Window menu. MixMusic remembers it
  between starts, as `keepOnTop` in settings.json. The mini player stays
  on top either way (#350).
- The toast of a track that couldn't play has Details: what MixMusic
  tried, in turn, and why each try failed, such as YouTube's player API,
  yt-dlp, the stream, a download or the file, with the time. Copy puts
  them on the clipboard as text ready for an issue, without your
  accounts' names, cookies, tokens or your home folder's name. Settings ›
  About › Recent playback errors keeps the last 10 until MixMusic closes
  (#351).
- Choose what your Discord status shows, in Settings › Desktop under Show
  what plays on Discord: its two lines, from placeholders such as
  `{title}`, `{artist} · {album}` and `{service}`, the cover, a badge of
  YouTube Music, Spotify or a file on your computer at the cover's corner,
  the time left, and a Listen button that opens the track on its service.
  Keep while paused keeps a paused track, marked as paused, where a pause
  cleared it. A preview, as Discord's card has it, follows what you choose
  and type. At first it shows what it always did (#352).
- Control MixMusic on another computer of the same network: turn on
  Settings › Desktop › Remote control there, and it shows in the devices
  menu of the cast button here. Choose it, pair once with the code of 6
  digits it shows, and its page here shows what plays there, with play,
  pause, next, previous, seeking, the volume and the tracks after it.
  Settings › Desktop › Remote control lists the computers paired, each
  with Remove. There is no server and no account: the two computers find
  each other on the network and talk directly, encrypted, each sure of
  the other's key since the pairing (#353).
- On the page of another computer that MixMusic controls, its queue works
  as this computer's does: play a track of it, drag one onto another to
  move it, take one out, or clear it. The page's Move to button moves
  what plays here to that computer: the queue, the track and where it is,
  with shuffle and repeat, and pauses it here. Its tracks of YouTube Music
  and Spotify play there as that computer plays them; a music file of
  this computer plays from that computer's own file of the same song, by
  its tags, or is left out, which this computer tells (#353).
- Stats has a Your year tab, which looks back at a year of your own
  history: the minutes you listened, your top five songs, artists and
  albums, the month you listened most, the song the year began with, the
  song you played most often in a day, and the new artists you found.
  It shows for past years that have plays, and for the current year from
  December. Save image makes a card of it in your theme's colours, as a
  square or, with your top artists and albums too, as a tall one for a
  story (#354).
- Collaborate on playlists through YouTube Music and Spotify: Invite
  collaborators, in the More menu of a playlist of yours on YouTube
  Music, turns its collaboration on and copies the invite link, asking
  first to make a private playlist unlisted, which collaborators need,
  and Stop collaboration turns it off; Make collaborative does the same
  for a playlist of yours on Spotify, as Spotify's own apps do. Library ›
  YouTube Music and Library › Spotify list the playlists of others you
  collaborate on, with who made them, apart from yours. Add to YouTube
  Music playlist and Add to Spotify playlist, in a track's menu, add it
  to one of yours or one you collaborate on, and both are put in order by
  dragging, as a mix is; of a YouTube Music playlist you collaborate on,
  you take out the tracks you added. A mix's Share › As a YouTube
  Music playlist… makes it an unlisted playlist there, and copies its
  link (#355).
- Share, in the menu of a song, an album, a playlist or a mix, copies the
  link to its page, or to both its pages for a Spotify song MixMusic
  found on YouTube Music, and saves an image card of its cover, title
  and artist in your theme's colours, as a square for a chat or a tall one
  for a story. On the lyrics, Share lines saves the lines you choose as a
  card, with the song's cover, title and artist at its foot, and
  MixMusic's logo and name at its bottom right (#356).
- The mini player has a panel, one at a time, which its window grows to
  show, under it or above it at the foot of the screen, and opens with
  the next time: the queue, with your place in it, where a click plays a
  track and a right click opens its menu; the line of the lyrics sung
  now, word by word, and the next; the output devices, with the cast and
  Spotify Connect devices; and, after a track couldn't play, why, with
  Copy. It has shuffle and repeat too, and its progress seeks: click or
  drag it, or use its arrow keys, with the time under the pointer. Tab
  reaches every control, and Escape closes the panel (#371).
- Below the songs of a YouTube Music playlist of yours, Suggestions has
  five songs YouTube Music suggests adding to it, each with Add, and
  Refresh for five more. A song added joins the playlist at once, and
  the suggestions never play with the playlist (#380).
- A wavy progress bar: with Wavy progress bar on in Settings ›
  Appearance › Colour and type, the played part of the seek bar, in the
  player bar and on the now playing page, is a gentle wave that moves
  along while music plays and eases flat when you pause. It holds still
  while your system asks for less motion, and seeking works as before.
  It's off at first, and kept as `wavyProgress` in settings.json (#382).
- Choose the volume's curve: Volume curve in Settings › Playback ›
  Volume. Natural, the default, gives the slider even steps of loudness,
  each tenth of it 6 dB, as before; on Linear, the level grows evenly
  along the slider, so that its middle is 6 dB down rather than 30. The
  slider stays where it was when the curve changes. Spotify tracks play
  on the same curve, in MixMusic and on Spotify Connect, and so do the
  volume keys and the mini player's volume. It's kept as `volumeCurve`
  in settings.json (#383).
- Record memory use, in Settings › About, for a report of MixMusic taking
  too much memory: while it's on, MixMusic writes how it uses its memory
  to `memory.log` in the logs folder each minute, its Go heap's and the
  whole app's as the system tells it, and saves a heap profile there once
  it passes 1 GB, or when you press save a heap profile. They hold only
  how MixMusic uses its memory, nothing of your music or accounts, and
  Report a problem tells of them. It's off again at the next start
  (#384).
- Hide explicit content, beside Prefer clean versions in Settings ›
  Playback › Explicit content, and off at first: the songs, albums and
  videos Spotify or YouTube Music mark explicit don't show in the search
  and its suggestions, on Home, in Explore, on artists' pages, in the
  playlists and mixes of others, or in radios and autoplay, and never
  play, not even one you pick. Your own playlists, liked songs, library
  and queue list them dimmed, with a note, and Prefer clean versions
  stays on meanwhile, its albums' switch without the explicit version.
  Songs on this computer are explicit when their tags' content advisory
  says so. It's kept as `hideExplicit` in settings.json (#427).
- Play audio as your account, in Settings › Playback › Sound beside
  Quality, and off at first: while you're signed in to YouTube Music,
  MixMusic asks yt-dlp for each track's audio as your account, so a
  YouTube Music Premium account hears Premium's higher bitrate, Opus of
  format 774 or AAC-LC of 141, near 256 kbit/s. YouTube may flag an
  account used this way, and tracks may start more slowly, as the switch
  says. A track it can't get this way, or whose audio YouTube refuses,
  plays as before, found signed out. When MixMusic sees your account has
  Premium, it offers the switch once, and never turns it on by itself.
  It's kept as `audioAsAccount` in settings.json (#471).
- Sign in to YouTube Music with your own browser, where Google refuses
  the sign-in window: Settings › Accounts › YouTube Music lists the
  browsers found, of Firefox and Zen. The one you choose opens with a
  new, empty profile of its own at YouTube Music's sign-in; once you
  signed in there, MixMusic takes the session, closes the browser and
  deletes the profile, and keeps the session encrypted, as the window
  does. Closing the browser, cancel, or 10 minutes end it, and the
  profile goes too. Your own profiles are never read (#472).
- Lyrics are asked first of Better Lyrics, for lyrics timed word by word,
  which it has for some songs Unison doesn't; Unison and LRCLIB follow
  when it has none, is busy or can't be reached, and the line under the
  lyrics says which one they came from. It's asked only for tracks that
  have an album and a length (#473).
- A song's menu has a Copy submenu: Copy link (moved there), Copy title,
  Copy artist, which copies all of its artists separated by commas, and
  Copy "Artist - Title" (#474).
- Track info of a YouTube Music track tells how its stream was found:
  through YouTube's player API, or yt-dlp's quick or full run, with the
  arguments yt-dlp ran with, your session's file, tokens and home folder
  hidden, and whether it was asked for as your account or signed out.
  Copy stream URL copies the address of the audio MixMusic plays, which
  stops working after a few hours and is tied to this network (#475).
- Homebrew installs MixMusic on a Mac, and `brew upgrade` updates it:
  `brew install --cask fzn0x/tap/mixmusic` (#476).
- Let AI assistants control MixMusic over MCP, the Model Context
  Protocol: turn on Let AI assistants control MixMusic in Settings ›
  Desktop, and add the command it shows, MixMusic with --mcp, to an
  assistant such as Claude Desktop. It can tell what plays and what comes
  next, play, pause, skip, go back, seek, set the volume, search and play
  or queue what it finds, and play your liked songs, mixes and
  playlists. Each thing it does shows a toast. Only the assistants of this
  computer reach it, with a key MixMusic keeps in its data folder, and
  turning it off ends every session at once (#477).
- On Windows, Settings › Desktop › Windows Firewall tells whether other
  computers and cast devices on your network can reach MixMusic, for
  remote control and casting, and why not when they can't: Cancel on
  Windows' question, a public network, "Block all incoming connections"
  or an organization's firewall. **Allow** lets MixMusic in on private
  networks with one approval from Windows, an administrator's, which a
  user who isn't one can get too; **network settings** opens the page that
  makes a network private. Remote control's group says so while it's on,
  and a cast device that can't reach MixMusic points there (#496).
- Settings › Playback › Spotify tracks tells how to hear Spotify in
  lossless: Spotify streams it only to its own apps and some Spotify
  Connect devices, so it plays with On Spotify Connect alone, once it's on
  in the Spotify app (profile picture › Settings and privacy › Media
  quality › Lossless), or, for another Spotify device, from the phone's
  devices menu › Change quality settings › Lossless. It needs Premium, or
  Premium Platinum where Spotify sells Lite, Standard and Platinum plans
  (#498).

### Changed

- When YouTube's player API gives MixMusic no stream, as while it rests,
  yt-dlp first finds the track's audio a quick way: as YouTube's app for
  visionOS alone, which needs no JavaScript challenge solved, rather than
  the several seconds of the computer's time the full way takes. The full
  way runs when the quick one finds no audio, and for 5.1 surround mixes.
  The log tells which way found the stream, and how long each took (#378).
- When YouTube's player API refuses three tracks in a row, MixMusic asks
  for the third once more with a new visitor ID, then leaves it alone for
  2 minutes rather than 30, and twice as long each time it's refused
  again, up to 30 minutes: tracks found by the slower yt-dlp meanwhile
  were a delay that lasted half an hour. A track the player API doesn't
  answer for in time counts as a refusal, and the next waits 2 seconds
  for it rather than 4. The log says how long it rests (#379).
- Adding a song to a YouTube Music playlist or a mix that holds it
  already says "Already in" the playlist, with Add anyway, which adds it
  a second time, as YouTube Music does. Other refusals say what they
  are, rather than that the song may be in the playlist already (#381).
- Unison's lyrics now credit the person who submitted them, as Unison
  asks of apps from 7 February 2027: "lyrics from Unison · submitted by
  <name>", with Unison linked to the song's page there and the name to
  their page. A lyrics card made from them names both too. Other sources'
  credits link their names rather than print their addresses, and
  MixMusic asks Unison at its new address, unison.betterlyrics.org (#494).

### Fixed

- A song or a folder of music whose name isn't valid UTF-8, as on some
  Linux drives, plays and stays in the library after a restart. Such a
  song no longer fails as File not found until the scan ends, nor reads
  again in every scan, and such a folder no longer shows as not there:
  settings.json and the index of the music on this computer keep their
  paths in base64. So do the downloads folder, the color file and the
  yt-dlp of your own (#367).
- A folder of music whose subfolder can't be read, as one MixMusic isn't
  allowed to read, or whose drive is unplugged partway through a scan,
  keeps its songs in the library until a scan reads it again: a song
  leaves only once its file is truly gone. Settings › Playback › Music on
  this computer tells how many folders in it can't be read (#368).
- A downloaded song, or one on this computer, whose file can't be read
  no longer waits for the network while you're offline, which wouldn't
  help: it's tried again at once, and then skipped, saying why, as File
  not found or Can't read the file, rather than that the network failed
  (#369).
- An MP3 on this computer of a variable bitrate, whose Xing or VBRI
  header counts its frames but which has no LAME tag, shows its real
  length in the library and as it starts to play: MixMusic took its first
  frame's bitrate for the whole file, which can be far off. A header that
  counts more frames than the file could hold no longer makes a track
  hours long. The music on this computer is read once more after the
  update, so the songs already there get their real length too (#370).
- A Spotify track played in MixMusic no longer runs on past its end when
  a YouTube Music song comes after it in the queue: its time counted on
  past the track's length, and the next song never played. Now the next
  song plays, and the time stops at the track's end (#373).
- YouTube Music tracks no longer start up to half a second late while
  MixMusic waits to learn whether they have a 5.1 surround mix, which on
  a slow connection often came late or not at all. A track starts as
  soon as its stereo audio is found, whether 5.1 surround is on or off,
  and the 5.1 button shows a moment later, once YouTube says the track
  has a mix; with 5.1 on, the track then plays it from where it is (#377).
- Installing an update no longer fails when GitHub's address of the
  newest release's files times out (504 Gateway Timeout) while the
  release itself answers: MixMusic reads the update from the release's
  own address instead (#412).
- Installing or updating yt-dlp no longer fails when GitHub's address of
  the newest release's files fails while the release itself answers:
  MixMusic downloads it from the release's own address instead (#431).
- A song on this computer whose file is cut short while it plays now
  says "Can't read the file" and moves on, instead of ending at the cut
  as if the song were over. Seen with FLAC and MP3 files
  (#456, #466).
- With "Play 5.1 surround when a track has it" on, a YouTube Music track
  with a 5.1 surround mix no longer sits silent for some 5 seconds while
  yt-dlp finds its mix and YouTube starts serving it, and turning 5.1 on
  mid-track no longer silences it either. The track plays in stereo
  meanwhile and goes on in 5.1 from where it is once the mix is ready; a
  mix that can't be had leaves it in stereo, saying why. A mix found
  before, or in the offline cache, still plays at once (#457).
- Stats › Your year's story card starts with a file name of its own,
  "MixMusic 2025 story.png", so that saving it beside the square card
  no longer offers to replace that one (#458).
- An album's edition named after a colon, as "…: Deluxe Edition", or with
  words of its own beside a word such as Deluxe, Expanded, Anniversary or
  Edition, now joins its album's tile, as other editions do (#459).
- MixMusic with remote control on no longer freezes as it starts, and
  turning remote control on or pairing for the first time no longer can
  either (#464).
- A track YouTube plays only to signed-in viewers, as M83's "Midnight City"
  signed out, says so in plain words, and that Play audio as your account
  can play it, rather than yt-dlp's advice on cookies; and the log keeps
  each track that couldn't play, with why, for a report of the problem
  (#511).
- An MP3 of a variable bitrate cut short, as the start of a longer file,
  lists as long as it plays, rather than less than half of it (#514).

## [0.5.10] - 2026-11-08

Play the music files on your computer beside Spotify and YouTube Music
(#317). On macOS, MixMusic plays Spotify itself, as on Windows, and the
visualizer hears it (#295, #304). Follow artists without an account,
and see their new releases on Home (#310). The search finds YouTube's
videos, such as DJ sets (#331), its suggestions play songs and open
albums, artists and playlists (#327), and a YouTube Music song can join
your library without a like (#328). Notifications show the track's
cover (#102), and a Flatpak comes for Linux on Arm64 (#294). MixMusic
takes about half the memory it took (#309), Aurora no longer makes the
app lag (#325), and a second start no longer crashes it (#305).
MixMusic 0.3.0 and later offer this version in Settings › About, except
the Linux x64 copies of 0.5.6, which don't start: install it from the
release page.

### Added

- The notification of a track that starts shows its cover, a track on
  this computer's too, cut to its centre square as the player bar shows
  it: in place of the tray icon on Windows, attached on macOS, where it
  grows as the notification expands, and as the notification's image on
  Linux. A cover that hasn't downloaded within 2 seconds leaves the
  notification without one, as before (#102).
- MixMusic builds from source as Flathub builds apps, and CI checks that
  build with every change. MixMusic isn't on Flathub for now. A copy
  built this way calls itself Flathub in Settings › About, offers no
  `.flatpak`, and runs the yt-dlp that comes with it rather than
  downloading one (#293).
- A Flatpak for Linux on Arm64, `mixmusic-<version>-linux-arm64.flatpak`,
  beside the x64 one, for the Raspberry Pi 5, Asahi Linux and Snapdragon
  laptops: `flatpak install ./mixmusic-<version>-linux-arm64.flatpak`.
  In an Arm64 Flatpak, Settings › About offers each new version's Arm64
  bundle (#294).
- On macOS, MixMusic plays Spotify tracks itself, with no Spotify app
  open, as on Windows: In MixMusic, from Spotify in Settings › Playback,
  the default of a new install. Spotify's own player plays them, at
  Spotify's quality, with FairPlay, macOS's own protection for Spotify's
  audio, and MixMusic shows among your Spotify devices. It needs Spotify
  Premium. An install that chose a way before keeps it (#295).
- On macOS 14.2 and later, the visualizer and the plugins' analyser hear
  the Spotify tracks MixMusic plays itself, as on Windows. macOS asks
  once, the first time the visualizer would hear one, whether MixMusic may
  record what other apps play; MixMusic only analyzes that audio, and
  never records or sends it. It hears Spotify only while the visualizer or
  a plugin shows it (#304).
- Follow artists without an account: signed out of their service,
  Follow on an artist's page keeps them in MixMusic, and signed in, it
  follows them on YouTube Music or Spotify, as before. Follow and
  Unfollow are in the page's More menu and in the menus of artists'
  tiles too. Library › Artists lists the artists you follow, in MixMusic
  and on each service, and Home's "New from artists you follow" shows
  their albums and singles of the last eight weeks, or of this year where
  YouTube Music tells only the year. MixMusic asks for an artist's
  releases at most every 12 hours, and never follows on a service on its
  own (#310).
- The system's media controls, Windows' media flyout, Now Playing on
  macOS and MPRIS on Linux, show the cover of a track on this computer,
  as they show an online track's (#317).
- Play the music files on your computer beside Spotify and YouTube Music.
  Add folders of music in Settings › Playback › Music on this computer,
  and Library › On this computer lists their songs, albums and artists,
  with the tags and covers your files hold; the search finds them too, in
  a section of their own. Open files with Open music files… (Ctrl+O, ⌘O
  on macOS), or drop them on the window, and they play at once. MixMusic
  plays MP3, without gaps, FLAC, WAV, M4A, and Opus and Vorbis in Ogg,
  reads a folder again only where files changed, and uploads nothing.
  Tracks on this computer join the queue, your mixes and your liked songs;
  one whose file is gone shows greyed, as File not found, and is passed
  over (#317).
- The search box suggests songs, albums, artists and playlists from
  YouTube Music below the searches it suggests, each with its cover and
  what it is and by whom. A song plays at once, with its radio after it
  in the queue when Autoplay is on; an album, artist or playlist opens
  its page. The arrow keys move through them all, and in a short window
  the suggestions scroll (#327).
- Keep a YouTube Music song without liking it: Add to library in a
  song's menu saves it to your library on YouTube Music, as its own Save
  to library does, so it stays out of your likes, which shape what
  YouTube Music recommends. Library › YouTube Music lists them in Songs
  in your library, whose menus take them out again (#328).
- The search finds YouTube's videos too, such as DJ sets, live
  recordings and fans' uploads, which aren't songs of YouTube Music's
  catalog: All shows the first five under the songs, and a new Videos
  pivot lists every one (#331).

### Changed

- On Windows 11, the tray icon's menu opens above the taskbar, centred on
  the icon, as the system's own menus do. On Windows and Linux, the
  sidebar's labels are in Selawik Semilight, as on macOS, rather than in
  Light (#102).

### Fixed

- No notification repeats what the mini player shows while it is in
  front, as none does for the main window: neither the track that starts
  nor a like or a dislike, as from a global shortcut. On a MacBook, the
  track's notification doesn't show either while the player around the
  notch is open (#289).
- The synced lyrics of a music video longer than its song, as one that
  opens with a scene before the song, no longer light up each line too
  early: LRCLIB's lyrics, timed for the song, show without their times,
  with a note saying so. Lyrics Unison has of the video itself stay
  synced (#290).
- The downloads no longer ship `resources.go`, a file of MixMusic's
  source code, nor copies of its icons that it never reads beside the
  app: the Linux archive holds `mixmusic`, `mixmusic.desktop` and
  `mixmusic.png` alone, and the `.deb`, the `.rpm`, the AppImage, the
  macOS app, the Windows installer and the portable zip lose them too
  (#303).
- MixMusic no longer crashes when it's started again while it's still
  starting, as by a second double-click, or by opening it while it starts
  at login. It finishes starting, then shows its window. A click on its
  Dock icon on macOS during the start no longer crashes it either (#305).
- MixMusic takes about half the memory it took while it plays: on a Mac,
  about 200 MB rather than about 400 MB. The artwork in the sidebar, which
  turns over now and then to show what plays next, left behind what it
  drew for each turn (#309).
- A Spotify artist's page asks for their albums and singles ten at a
  time, the most Spotify now allows, so they show again where Spotify
  refused the larger page (#319).
- Aurora no longer makes the whole app lag. Its northern lights had the
  graphics card paint the window over and over in every frame: on a Mac,
  pages scrolled at about 16 frames a second, and the lights alone kept
  the graphics card 80% busy. They look the same, pages scroll at 60
  frames a second as in the other themes, and the drifting lights take
  about 6% of it. Glasshouse's lights, drawn the same way, scroll
  smoothly again too (#325).
- On a MacBook, the black of the player around the notch is square
  against the top of the screen, as meant: its rounded corners reached a
  few pixels down into it, which left its top corners slightly
  see-through (#335).

## [0.5.9] - 2026-11-06

Podcasts from YouTube Music and Spotify, which start where you left them
on another device (#10, #231). Layouts apart from the theme: MixMusic
opens in Blend, the new default, after the update, and Tiles keeps the
look you had (#68); four new themes come with them, and the colours of
pywal, matugen or a file of your own (#68, #74). New too: downloads
that play without the network (#78), dislikes (#77), global shortcuts
(#80), signing in to YouTube Music from a browser (#96), skipping songs
made with AI (#97), speed (#99, #198), the picture of music videos
(#103), live streams (#123), 5.1 surround (#124), casting (#201) and a
player around a MacBook's notch (#46). Lyrics come from Unison first,
can be translated, show in Latin letters, and light word by word
(#135, #136, #137, #197, #238, #243). MixMusic connects through
Windows' proxy (#228), reads playlists of up to 20,000 tracks (#195),
reaches your YouTube Music history again (#261), and plays from another
YouTube server when one doesn't answer (#262). MixMusic 0.3.0 and later
offer this version in Settings › About, except the Linux x64 copies of
0.5.6, which don't start: install it from the release page.

### Added

- Podcasts from YouTube Music and Spotify: a podcasts pivot in the search
  finds shows and episodes, a show's page lists its episodes newest first,
  with their days and lengths, and Library › Podcasts keeps the episodes
  you're listening to and the shows you follow, which are saved on their
  service too when you're signed in. An episode plays from where you left
  it, without a crossfade, and the queue that ends on one stops rather than
  start a radio; episodes don't scrobble, and the stats leave them out.
  Spotify's episodes play only from Spotify, in MixMusic or on Spotify
  Connect, and signing in to Spotify again lets MixMusic start them where
  you left them on another device (#10).
- A player around the notch of a MacBook's screen. While a track is
  loaded, the black around the camera widens with its cover, and bars
  that move while it plays. Click either side for a panel with the
  player, the progress and the line of the lyrics sung now; Escape, a
  click on either side or moving the pointer away for two seconds closes
  it, and its cover opens MixMusic on the now playing page. It shows over
  every app and on every Space, full screen too, leaves the keyboard in
  the app you were using until it opens, and stays while MixMusic is in
  the tray. Turn it off in Settings › On the desktop, which shows the
  switch only on Macs with a notch, or with `notchPlayer` in
  settings.json. Other Macs, external displays, Windows and Linux show
  nothing new (#46).
- Layouts, in Settings › Appearance, apart from the theme: Blend, now the
  default, has rounded shapes and springy motion on dense rows of big
  covers in cards, under bold headings; Expressive, after Material 3
  Expressive, has tonal fills, pill buttons and chips, large rounded
  cards, a floating player bar and springs; Crate is dense and
  restrained, so that the covers do the work; and Tiles is MixMusic's
  look so far, with flat tiles and giant lowercase words. Every theme
  shows in every layout. MixMusic opens in Blend after the update: to
  keep the look you had, choose Tiles. It's `layout` in settings.json
  too (#68).
- Four themes: Material and Material Dark, whose every colour is made
  of the cover that plays (with Follow the artwork, on by default), in
  Roboto Flex, and Walnut and Walnut Light, walnut and warm paper lit by
  tangerine, with heavy condensed headings. MixMusic grows by about
  0.5 MB with the two new typefaces (#68).
- Colours from a file, in Settings › Appearance: MixMusic wears the
  colours pywal or matugen make of your wallpaper, or those of a file of
  your own, and changes colour as the file does, with no reload. The theme
  keeps its type, corners and effects. MixMusic changes the file's colours
  that wouldn't read, keeping their hue; a file with one set of colours,
  as pywal's, decides whether MixMusic is light or dark, title bar
  included; and while Follow the artwork is on, as it is by default, the
  cover playing still sets the accent (#74).
- Dislike songs you never want to hear again: with the thumbs-down beside
  the heart in the player bar, on the now playing page and in the mini
  player, with Dislike in every track's menu, with Ctrl+D (⌘D on macOS),
  or from any app with a global shortcut of your own. MixMusic then passes
  over them as the queue moves on, forward and back, moves on at once from
  the song you disliked as it plays, and leaves them out of radios; a
  toast's undo takes a dislike back and goes back to the song where it
  was. A song you pick yourself still plays, and the play buttons of
  albums, playlists, mixes and artists start at their first song you don't
  dislike. A song is liked or disliked, not both: disliking a liked song
  unlikes it, on Spotify too. Signed in to YouTube Music, dislikes of its
  songs go there too; Spotify takes none, so those stay in MixMusic. The
  library lists them in a new disliked pivot, the queue shows the songs it
  skips, and Settings › Playback turns the skipping off. The mini player's
  artwork is narrower, to make room for the button. Plugins get
  `api.library.isDisliked` and `setDisliked` (#77).
- Downloads: download tracks, albums, playlists, mixes and your liked
  songs from their menus and pages, and they play without the network.
  They stay until you remove them, apart from the offline cache, and
  gather in Library › Downloads, where you see what downloads and why one
  failed. Spotify tracks download as their recording on YouTube Music.
  Track rows show a mark for each download. Two download at a time, in the
  quality of Settings › Playback, and they wait while you're offline, on a
  metered connection unless you allow it, and when YouTube turns requests
  down, going on where they stopped, after a restart too. Settings ›
  Playback shows them, the folder they're in, which you can change, and
  the switch for metered connections. A live stream doesn't download: a
  playlist holding one downloads the rest, and once MixMusic has found it
  live its menu offers no Download. While you're offline, the queue now
  skips tracks that aren't downloaded or cached, without an error for
  each, and waits for the network only once none is left (#78).
- Global shortcuts: keys of your own that play or pause, skip, turn the
  volume up or down, mute, like what plays or show MixMusic whichever
  window is in front, with its window closed to the tray too. Record them
  in the new "from any app" group at the top of Settings › Shortcuts.
  None are set on a new install. They need Ctrl, Alt or the Windows key
  (Super on Linux, ⌘ or ⌃ on macOS); F1 to F12 may stand alone, but F12
  on Windows. While MixMusic runs, those keys do nothing else, in its own
  window too, so a window shortcut of another command gives them up.
  Keys the system refuses, being in use already, stay yours, with the
  reason on the row and try again; MixMusic tries again at each start.
  Liking from another window shows a notification when notifications are
  on. The media keys stay as they are (#80).
- Sign in to YouTube Music without the sign-in window, in Settings ›
  Accounts: import the session of a browser you signed in with (Firefox,
  Chrome, Chromium, Edge, Brave, Opera, Vivaldi, Helium, Zen, and Safari
  on macOS), which MixMusic reads with its yt-dlp, keeping YouTube's
  cookies alone, or paste the Cookie header of a signed-in tab. A session
  signed in to several Google accounts, or with brand channels, asks
  which to use, and keeps it beside the session. Close the browser before
  you import; recent Chrome on Windows seals its cookies, so use Firefox
  or paste a header there (#96).
- Skip songs made with AI, in Settings › Playback and off by default: as
  the queue moves on by itself, at the end of a song, on Next and
  Previous, into autoplay's radios, and from the play and shuffle buttons
  of a list, MixMusic passes over the songs YouTube labels as made with
  AI. YouTube labels only some of them, so others still play. A song you
  pick by name plays anyway. Skipped songs stay in the queue, dimmed, and
  one notice tells of them. MixMusic asks YouTube about each song once,
  signed out, which can add up to half a second before a song you skip
  to starts; a song YouTube doesn't answer for within 10 seconds plays.
  Spotify songs are checked by their recording on YouTube Music when they
  play from there (#97).
- Play songs faster or slower, from half speed to three times, at their
  own pitch: Settings › Playback › Speed, or Speed up, Slow down and
  Normal speed in the command palette, which have no keys until you give
  them some in Settings › Shortcuts. The player bar shows the speed after
  the artists while it isn't 1×. The clock, the seek bar and synced lyrics
  keep the track's own time, a crossfade lasts the seconds you hear, and
  Last.fm counts how much of a song you heard. The system's media
  controls move on at the speed, and setting the rate over MPRIS sets it.
  Spotify plays its own tracks at their own speed, and live streams play
  as they're broadcast (#99).
- Music videos can show their picture on the now playing page, in place of
  the cover: turn on "Show the video of music videos" in Settings ›
  Playback, or press the video button beside the transport while one
  plays. The picture is muted and follows MixMusic's own sound, pausing
  and seeking with it. It shows only for official music videos and
  uploads, never for songs or live streams, and keeps the cover where the
  system has no web view (WebView2 on Windows, WebKitGTK on Linux). The
  picture is fetched as it plays, about 3 MB a minute at 360p, the lowest
  quality with data saver, and nothing while it's paused or not shown: on
  another page, with the window hidden or minimized, or with the mini
  player open. While the system asks for less motion, a button on the
  cover plays it. A web view then runs beside MixMusic, which takes memory
  until a minute after the last picture (#103).
- Live streams play, such as YouTube's 24/7 radio channels: from about 15
  seconds behind the broadcast, for as long as it goes on. The player bar
  and the mini player say "live" in place of a time and a length, with no
  seeking, and Previous goes to the track before. A live stream ends only
  when its broadcast does, isn't kept in the offline cache, and isn't
  scrobbled to Last.fm, which hears only that it plays; Discord shows how
  long it played. It plays at its own level, as YouTube measures none for
  Even loudness. After a pause of up to about an hour it goes on from
  where it was, after a longer one from near the live edge. Data saver
  plays its 22 kHz stream (#123).
- For developers: an AC-3 decoder in Go (`ac3`), written from the ATSC
  A/52 standard: every channel layout up to 5.1 and every tool of the
  standard, decoded into six channels, with the stereo downmix each
  stream's own mix levels ask for, and the `dac3` box of MP4 files (#124).
- For developers: the `ac3` package decodes E-AC-3 too, of ATSC A/52's
  Annex E: frames of 1 to 6 blocks, spectral extension and the adaptive
  hybrid transform among its tools, and the 5.1 of a stream of more
  channels or of objects; and reads the `dec3` box of MP4 files (#124).
- 5.1 surround: a track YouTube Music has a 5.1 surround mix of, beside
  its stereo one, shows a 5.1 button by the player, which plays the
  surround mix from where the stereo one was. On a 5.1 output device the
  six channels play as they are; on headphones or two speakers they are
  mixed down to stereo, as the track's own downmix levels say. The choice
  stays for later tracks: "Play 5.1 surround when a track has it" in
  Settings › Playback, off by default. While it is on, stereo tracks play
  on the front left and right speakers of a 5.1 system, the surround mix
  of a track goes to the offline cache beside its stereo audio, and a
  surround mix that can't play gives way to the stereo one. The surround
  mix plays at the speed you set, as the stereo one does; downloads keep
  the stereo audio, which plays while you're offline (#124).
- Lyrics come from Unison first, an open, crowdsourced database of
  lyrics, then from LRCLIB, then from YouTube Music, so more tracks have
  synced lyrics. Unison is asked by the track's video ID, or by its
  title, artist, album and length, and the lyrics panel ends its lyrics
  with "lyrics from Unison (https://unison.boidu.dev)", as their licence
  asks. While Unison is out of reach, lyrics come from LRCLIB as before,
  after a wait of 3 seconds at most (#135).
- Lyrics in another language can be translated: turn on "translate"
  beside the lyrics, in the lyrics panel or on the now playing page, and
  each line shows its translation under it, smaller, moving with it in
  synced lyrics. The switch shows for lyrics in another language than
  the one they translate to, the system's by default, which "Translate
  lyrics to" in Settings › Playback changes, and is remembered for the
  next song in the same language. While it's on, the lyrics of the track
  playing and its video ID go to Unison, which has Google translate them;
  nothing is sent while it's off, as it is by default. Each translation
  is kept on disk, so a song is translated once. When the service is
  busy, the lyrics show untranslated with "Translation isn't available
  right now." and try again (#136).
- Japanese lyrics can show in romaji: turn on "romaji" beside them, in
  the lyrics panel or on the now playing page, then choose "romaji
  under" or "romaji only", as "kyō wa ii tenki" for 今日はいい天気. With
  translate on too, a line shows the Japanese, its romaji, then its
  translation. The romaji is made on your computer, and the lyrics
  aren't sent anywhere for it. The first time, MixMusic downloads the
  dictionary of the readings of kanji, 11.7 MB, from GitHub, and keeps
  it in its cache: until it's there, or while it can't be downloaded,
  kana show in romaji and kanji as they are. While Japanese lyrics show
  in romaji, MixMusic uses some 90 MB more memory, which it gives back a
  few minutes after (#137).
- Lyrics in Korean, Chinese, Russian or Arabic can show in Latin letters:
  turn on "romanize" beside the lyrics, then choose "romanized under",
  each line with its romanization under it, or "romanized only", in
  place of the line. With translate on too, a line shows the original,
  its romanization, then its translation. The choice is remembered for
  the next song in the same language. Arabic's romanization comes with
  the translation from Unison: while it's on, Arabic lyrics go to Unison
  with the track's video ID (#137).
- Lyrics timed word by word, as Unison has many, light each word of the
  line sung now as it's sung, in the lyrics panel and on the now playing
  page: the word fills with the accent from its start to its end, words
  sung stay lit, and words to come keep the colour of the lines to come.
  Background vocals light the same way. Lyrics timed line by line show as
  before, and so do lines shown in Latin letters in their place, which
  light whole. While the system asks for less motion, each word lights
  whole as it starts. Plugins reading lyrics get the words and their
  times too (#197).
- A speed button by the player, beside the volume, shows the speed while
  it isn't 1× and opens a menu of steps, from 0.75× to 2×, with a slider
  for the rest. The mini player has the steps in its menu, on a right
  click. Podcasts get a speed of their own, Podcasts in Settings ›
  Playback › Speed, 1× at first: episodes play at it, songs at theirs, and
  the button, the command palette's Speed up, Slow down and Normal speed,
  and the rate the media controls set change the speed of the kind that
  plays. While Spotify plays its own tracks or episodes, or a live stream
  plays, the button is dimmed, and its tip tells why (#198).
- On Linux, Settings › Accounts imports a YouTube Music sign-in from
  Firefox, Chrome, Chromium, Edge and Brave installed from Flathub too:
  each shows in the list of browsers as "Chrome (Flatpak)" and so on,
  apart from the same browser installed otherwise. MixMusic's Flatpak may
  read their profiles, read-only, to do so (#199).
- Scrolled down a playlist, an album, an artist or your liked songs, the
  top bar shows what you're in: its cover, its name, and Play, Shuffle
  and Download, which fade in as the page's head scrolls away, and show
  at once when your system asks for less motion. In a narrow window the
  name shortens, and Download moves into the bar's menu. The search and
  Sort of a playlist's tracks, and of your liked and disliked songs, stay
  pinned under the top bar while the list scrolls, and what you search
  or sort there shows from the list's start. Liked songs get Play and
  Shuffle buttons of their own (#200).
- Casting: a cast button by the player, shown while a Chromecast, a
  Google Home or Nest speaker, or a TV with Chromecast built in is on your
  network, lists them by name and model, and moves what plays there from
  where it was; "This computer" brings it back. The device plays YouTube
  Music tracks, and Spotify tracks in "Match" mode as their YouTube Music
  recording, with their cover, title and artist on its screen; Spotify
  tracks that play on Spotify Connect, or in MixMusic itself, stay where
  they play. Play, pause, seek, next, previous and the volume act on the
  device, and its own buttons and remote show in MixMusic. The queue stays
  in MixMusic, which sends each track as the one before ends, so tracks
  don't crossfade on a device. The device fetches the audio from MixMusic
  while casting, which may ask the first time whether MixMusic may take
  connections from your network: Windows' firewall does, and macOS asks
  for the local network. Live streams don't cast yet (#201).
- An episode shows its details where a song shows its lyrics: the side
  panel says Details, and it and the now playing page show the show, the
  views, the day it came out and its length, then the whole description.
  The show's name opens its page, times in the description, as 12:34 or
  1:02:03, play the episode from there, and links open in the browser.
  The chapter that plays lights up, and the notch player shows it with
  those before and after it. The details come from YouTube Music's
  Details tab, or from Spotify, when an episode plays, and are kept
  (#226).
- A playlist, an album, a mix or your liked songs that you downloaded
  download the songs added to them since on their own, as you open their
  page or refresh it. Over a hundred songs at once, or a gigabyte, wait
  for you to choose Download more, as a notice tells. A song that failed
  isn't tried again, and one whose download you removed isn't downloaded
  again: Download more still offers them. Songs taken out of a playlist
  stay downloaded with it until you remove its download. Download songs
  added later, in Settings › Playback, turns it off (#227).
- Pull a page down past its top to refresh it, with two fingers on a
  touchpad, a finger on a touchscreen, or the mouse wheel turned up there
  three notches or more. A strip above the page grows with the pull and
  says when letting go refreshes; the refresh is Refresh this page's,
  with its spinner and its toast when it fails. Scrolling that carries
  the page up to its top, a fling's momentum among it, never pulls, nor
  does Shift+scroll on a shelf, scrolling sideways, or scrolling the
  lyrics on the now playing page. Pages Refresh is dimmed on don't pull,
  and while your system asks for less motion the strip opens and closes
  at once (#229).
- The mini player has a volume button, after the heart and the
  thumbs-down: a click mutes and unmutes, the wheel over it turns the
  volume up and down a step a notch, as Volume up and Volume down do, and
  a small slider shows above it while the pointer is over either. Tab
  reaches the button, and goes on into the slider, whose arrows set the
  volume; Escape closes it. The wheel turns the player bar's volume too.
  The mini player's artwork is narrower in its narrowest window, to make
  room for the button (#230).
- Signed in to YouTube Music, an episode starts where you left it on
  another device, when that's newer than where you left it in MixMusic,
  and one you finished there starts from its start. While an episode
  plays, MixMusic tells YouTube Music how far you got, as its own player
  does, so that YouTube Music on your phone goes on from there. The switch
  that adds what you play to your history, in Settings › Accounts,
  governs it too (#231).
- Lyrics in every major script show in Latin letters made on your
  computer, nothing of them sent, and the "romanize" switch shows for
  them at once: Korean by the Revised Romanization, with its sound
  changes ("한국어" is "hangugeo"); Chinese in pinyin with tone marks, a
  character of several readings read by its word ("银行" is "yín háng"),
  simplified and traditional; Russian, Ukrainian, Belarusian, Bulgarian,
  Serbian, Macedonian, Kazakh, Kyrgyz and Mongolian, each by its own
  system; Greek, Armenian and Georgian; Hindi, Bengali, Punjabi,
  Gujarati, Odia, Tamil, Telugu, Kannada, Malayalam, Sinhala and the
  other languages of their scripts; Thai, a syllable apart; Tibetan;
  Hebrew and Persian; and Amharic. The English of a line, as in K-pop,
  stays as it is. Lines timed word by word light each word in Latin
  letters too, and the notch player shows the lyrics in Latin letters as
  the panel does. Arabic still comes from Unison, whose romanization has
  the vowels Arabic doesn't write: until it comes, and when it can't,
  Arabic shows in Latin letters made on your computer (#238).
- Lyrics in Lao, Khmer and Burmese show in Latin letters made on your
  computer too, nothing of them sent, and the "romanize" switch shows for
  them at once: Lao by BGN/PCGN ("ຫຼວງພະບາງ" is "louang pha bang"), Khmer
  by the UN's system, its vowels read by their consonants ("ភ្នំពេញ" is
  "phnum pénh"), and Burmese by BGN/PCGN, its sounds voiced as said
  ("မင်္ဂလာပါ" is "min ga la ba"), each a syllable apart. Lines timed word
  by word light each word in Latin letters too (#243).

### Changed

- The system's media controls (the Windows media flyout, macOS's Now
  Playing, and the desktop's controls on Linux) take each cover from the
  covers MixMusic keeps on disk, so a cover already shown in the window
  shows there at once, isn't downloaded again, and shows offline too. On
  Linux, the desktop reads it from a file in MixMusic's cache folder
  (`now-playing/`) rather than downloading it itself (#196).
- On macOS, the yt-dlp MixMusic installs starts in 0.2 seconds instead of
  8: MixMusic installs yt-dlp's unpacked build, which doesn't unpack Python
  again at every start. A track that only yt-dlp can play starts that much
  sooner, and so does Settings › Playback › Tools. The yt-dlp installed
  before is replaced a minute after MixMusic starts, at its update check,
  whatever its version. It takes about 120 MB on disk instead of 37 (#245).

### Fixed

- The notification of a new track shows again, once you hear it, while
  MixMusic is in the background. It never showed: the track changed while
  it loaded, and played only after. Between two tracks, Discord's status no
  longer goes away and comes back, the system's media controls no longer
  show the next track as paused for a moment, and the taskbar's play
  button no longer turns to Play and back (#145).
- While a track loads, it can't be paused or moved: the play button, the
  position and the lines of timed lyrics take no click until you hear it,
  and the keys, the media keys and the system's media controls do nothing
  either. A track counted as playing before its sound came, as YouTube held
  its audio back or Spotify's player still loaded it, and a move started
  its load over from there (#184).
- Spotify songs that play in MixMusic itself follow one another without a
  gap: Spotify goes on to the next by itself, where 1 to 2 seconds of
  silence came between them. MixMusic hears at once that a Spotify song
  ended, so a YouTube Music song after it starts without a wait too. When
  the queue changed meanwhile, as a song was played next, what Spotify
  went on to is silenced and the chosen song plays (#187).
- The sidebar shows MixMusic's name whole beside the logo. It showed cut
  short, as "mixmu…", in the Sakura theme, and in every theme with the
  compact density; it now shrinks a little where the theme's face is too
  wide for the sidebar (#191).
- With Crossfade on, a pause made in the last seconds of a song holds:
  the next song no longer fades in a moment later. Played again, the song
  fades into the next one while there's time, or the next one starts as
  it ends (#193).
- Choosing a YouTube brand channel never quietly uses the account itself.
  A brand channel YouTube lists without the ID MixMusic needs shows in the
  list, but can't be chosen, and says why. If YouTube Music still answers
  as the account itself after a switch to a brand channel, MixMusic goes
  back to the one used before and says so (#194).
- Playlists longer than about 1,000 tracks, and the songs liked on
  YouTube Music, are no longer cut short: up to 20,000 tracks are read.
  The first hundred or so show at once and the rest load beside them;
  Play and Shuffle, pressed meanwhile, wait for all of them, and the
  menu's queue items and the download show once they're read. A page
  that fails is tried again a few times, then the playlist says how many
  of its tracks loaded, with Try again; one past 20,000 tracks says where
  it was cut. Playing a long playlist from its tile, downloading it or
  copying it into a mix reads all of it first, which can take a while
  (#195).
- With the colours of pywal, matugen or a file of your own, the theme no
  longer goes back to the file's colours from before it changed, when
  Reload add-ons and the file's watch read it at the same time (#220).
- Removing the download of a playlist removes the songs taken out of it
  before you downloaded more of it, which used to stay downloaded for
  good (#227).
- On Windows, MixMusic connects through the proxy set in Windows'
  settings, as browsers do: a setup script, automatic detection or a
  proxy server, with its bypass list. It follows the setting as VPN and
  proxy apps turn it on and off. Before, it connected directly, so on a
  network that lets traffic out only through a proxy, songs were found
  but didn't play: "MixMusic could not reach YouTube's audio servers"
  (#228).
- Page titles and pivots are set in Selawik Light at every launch. In
  about half of them they were Selawik Semilight, heavier and wider, as
  the two faces both say they weigh 300 and the first registered won
  (#241).
- On macOS, Settings › Playback › Tools shows a JavaScript runtime you
  choose at once. It loaded for 8 seconds or more at each choice, as yt-dlp
  was asked its version again, and after a few choices in a row yt-dlp
  showed without it (#246).
- On macOS, MixMusic's name beside the logo shows whole: the window's
  buttons keep the top of the sidebar, with the button that folds it, and
  the logo and name go under them. The name was cut to "mix…", and the
  folded sidebar's button to unfold it was out of sight (#247).
- Ctrl and the keypad's + zoom in on Windows and Linux, and ⌘ and the
  keypad's + on macOS, where View › Zoom In now shows ⌘+. They did nothing,
  though the keypad's − zoomed out. As Ctrl+Shift+= does, they follow Zoom
  in while it keeps its own shortcut in Settings › Shortcuts (#251).
- A track YouTube Music has a 5.1 surround mix of shows the 5.1 button by
  the player, and plays the mix while "Play 5.1 surround when a track has
  it" is on. No track did: YouTube didn't list the mix where MixMusic
  asked for the stereo audio. The mix takes yt-dlp and a JavaScript
  runtime, which find it in a few seconds when it first plays (#257).
- In the Expressive layout, the sidebar's card of what plays shows whole
  above the floating player bar. In a window under about 800 px tall, as
  macOS's default one, it ran on under the bar, half of its title hidden;
  the sidebar's pages now sit a little closer there to keep the card's
  room, and in a window too short for it the card goes, in every layout
  (#258).
- A zoom chosen in the mini player is read out once, by the mini player.
  The main window, open behind it, showed it in a toast too, which screen
  readers read out as well. A zoom chosen in settings.json still shows
  its toast in the main window (#259).
- A track's "Add to YouTube Music playlist" lists your playlists the first
  time it opens. It said "Loading your playlists…" for as long as it was
  open, and listed them only once opened again. MixMusic now reads them
  once you're signed in, before any menu opens, and a playlist you make
  shows there at once. When YouTube couldn't answer, it says "Couldn't
  load your playlists", where it said "No playlists of yours", and asks
  again for the next time it opens (#260).
- Songs you play from YouTube Music reach your history there again, with
  "Add what you play to your YouTube Music history" on, so YouTube Music's
  home and radios learn from what you play in MixMusic. YouTube had begun
  answering MixMusic's request as if every video were unavailable, and no
  play reached the history. When YouTube gives no way to report a play,
  the log now says why (#261).
- A track whose audio is on a YouTube server that the network doesn't
  reach plays from another of YouTube's servers that hold it, as
  YouTube's own player does. It failed with "MixMusic could not reach
  YouTube's audio servers" after waiting on that one server for about 10
  seconds, while other tracks played fine; the next server is now asked
  within 3 seconds, and the tracks after it start with the servers that
  answered (#262).
- A song played from a shelf of the home page or Explore, such as Quick
  picks, counts as a play once it played 30 seconds, or half of a shorter
  one, as other songs do. It counted as soon as it started: skipped a
  second later, or failing to load, it still joined the history and
  Recently played, and went to the YouTube Music history (#264).
- A show saved on YouTube Music or Spotify, as when you followed it in
  another profile or on your phone, says Following on its page, and
  Following stops following it there. It said Follow, though Library ›
  Podcasts listed it under the shows saved there, and Follow followed it
  again (#271).
- A cover downloads once, however many windows and the system's media
  controls ask for it. Now and then, one that asked just as its download
  for another ended downloaded it a second time (#272).
- Spotify songs that play in MixMusic itself follow one another without a
  gap also after a seek into a song's last seconds. More than a second of
  silence came before the next song then, or a song of the queue was
  skipped: Spotify stops on the song a moment while it loads the next, and
  MixMusic took that for the end and told it to play the next song itself.
  A Spotify song sought into its last second no longer starts over instead
  of moving on (#273).
- An episode played from a show's page starts where you left it, in
  MixMusic or on another device, whatever played before. It started from
  its start when what played before was at the same place in its queue,
  as the first episode played while the first track of the queue before
  was current (#275).
- Lyrics are offered "synced" only when their lines can be followed in
  time. Lyrics of one timed line, or of lines all at one time, as LRCLIB's
  "probe" for Never Gonna Give You Up, offered it, and never moved; they
  are plain now, and another source's lyrics take their place when it has
  more of them (#277).

## [0.5.8] - 2026-11-02

Delete the playlists you made on YouTube Music, and take saved ones out of
your library (#75). F5 (⇧⌘R on macOS) refreshes a page without restarting
MixMusic (#92). A box on the Settings page finds a setting as you type its
name (#93), and what you save to `settings.json` applies while MixMusic
runs (#81). "Add to YouTube Music playlist" lists your playlists again
(#75), and "use it" on a marketplace theme works while the themes follow
the system (#174). MixMusic 0.3.0 and later offer this version in
Settings › About, except the Linux x64 copies of 0.5.6, which don't start:
install it from the release page.

### Added

- Signed in to YouTube Music, delete a playlist you made there from the
  More menu of its page, or from its tile in Library › youtube music:
  "Delete from YouTube Music…" asks first, since it goes from YouTube too
  and can't be undone. The tile of a playlist you saved has "Remove from
  library" instead. Either leaves the library at once; mixes copied from
  the playlist, and the queue, keep their tracks (#75).
- What you save to `settings.json` applies while MixMusic runs, as if
  changed in Settings, and MixMusic reads the file again before it saves,
  so it doesn't write over an edit it hasn't read. A key you take out goes
  back to its default, as at start: taking out `spotifyClientId` signs you
  out of Spotify, and plugins enabled in the file start without asking. A
  mistake is told with its line and column, and the file stays as you
  saved it until you fix it; if MixMusic quits first, it keeps your text
  as `settings.json.broken`. A file with a byte order mark, or in UTF-16 as
  Windows PowerShell 5.1 writes it, reads now, a `settings.json` that links
  to your dotfiles stays a link, and a file that didn't read at start is
  told of. Settings › Desktop and the command palette open the file (#81).
- Refresh this page asks the services again for what the page shows,
  without restarting MixMusic: press F5 (⇧⌘R on macOS), or the new
  button after the back and forward arrows. The page keeps showing what
  it has until the answers come, with a spinner in the button meanwhile;
  if the refresh fails, as offline, it keeps what it showed and one
  toast says why. Home, searches, albums, artists, playlists, Explore,
  your Spotify and YouTube Music libraries, the lyrics, the marketplace
  (past the ten minutes MixMusic keeps the registry) and Settings' checks
  refresh; plugin pages and widgets render again, running their cleanup
  first. Ctrl+R (⌘R on macOS) stays Repeat. The command is in the
  command palette, Settings › Shortcuts and macOS's View menu; if you
  gave F5 or ⇧⌘R to another command, it keeps it and Refresh starts with
  no key. The button is dimmed on pages that always show what is
  current, as liked songs and stats (#92).
- Search the settings: a box on the Settings page finds a setting by its
  name, its description, its group or its section, regardless of case,
  accents or spelling ("color" finds Accent colour), and keeps its
  control, so it can be changed right there. The search is part of the
  page's location, so Back returns to it, and each group found links to
  its section. Whenever something is typed, the command palette ends its
  list with "Search the settings for …", and a new command, "Search the
  settings", opens the box; Settings › Shortcuts can give it a key. The
  box sits under the sections' names, and doesn't take the focus when
  Settings opens. Settings › Appearance draws faster too: its theme
  cards no longer remake every theme's look in every frame (#93).

### Fixed

- A track's "Add to YouTube Music playlist" lists your playlists again,
  where it said "No playlists of yours" since 0.5.0. When YouTube Music
  won't let a track into a playlist, the toast says so, and you stay
  signed in: a refused edit no longer asks you to sign in again (#75).
- The save button of an album or a playlist you saved on YouTube Music
  says "saved" again, and pressing it takes it out of your library.
  YouTube Music draws that button with new icons now: MixMusic said
  "save", and pressing it saved it again (#75).
- Home's jump back in tile, recently played and your mixes follow what
  you play and the mixes you make or delete, rather than keep what they
  held when Home first showed. When Spotify or YouTube Music can't load
  its shelves, Home now says so under the others, with try again, rather
  than leaving them out unsaid (#92).
- After try again, signing in to another Spotify account or a refresh,
  your liked songs on Spotify start again at the first page, rather than
  keep the pages load more brought before (#92).
- Resetting a shortcut in Settings › Shortcuts gives the command its own
  keys back, from the command you gave them to, rather than leave it
  with none (#92).
- "use it" on a theme's card in the marketplace works while the themes
  follow the computer's light or dark mode: the theme becomes the one of
  the mode the computer is in, as the "use it" of the toast after an
  install already did. It changed a setting that nothing showed, then
  went away as if the theme were in use (#174).

## [0.5.7] - 2026-11-02

MixMusic starts again on Linux x64: 0.5.6's x64 downloads asked for a
system loader only NixOS has, so they didn't start elsewhere (#166). If
yours updated itself to 0.5.6, it can't update on its own: install 0.5.7
from the release page, or run install.sh again. After a music video,
Autoplay and Start radio carry on with songs (#90). Linux on x64 also gets
a Flatpak (#79). MixMusic 0.3.0 and later offer this version in
Settings › About, except the Linux x64 copies of 0.5.6.

### Added

- A Flatpak for Linux on x64, `mixmusic-<version>-linux-amd64.flatpak`,
  which brings GTK, WebKitGTK, the tray's library and Node.js for yt-dlp
  with it: `flatpak install ./mixmusic-<version>-linux-amd64.flatpak`
  installs it, and fetches the GNOME runtime from Flathub the first time.
  Settings › About calls it a Flatpak and offers each new version's
  file. Inside it, MixMusic shows in the desktop's media controls under
  its Flatpak's name, starts at login through the desktop's Background
  portal, and asks that portal to play on with close to the tray on. Its
  settings and library are its own, in
  `~/.var/app/io.github.fzn0x.mixmusic`, apart from a .deb or AppImage
  copy's: the README tells how to bring them over. Report a problem now
  says how MixMusic was installed (#79).

### Fixed

- After a music video, Autoplay and Start radio carry on with songs.
  YouTube Music makes the radio of a video out of videos, so Autoplay
  queued 25 more music videos, Start radio 49, and Autoplay kept to videos
  from then on. A video's radio now starts from its song, and a cover or
  other upload without one from a song its radio suggests, or else the
  song of one of its videos. That takes about half a second longer, and a
  second for an upload. A radio of songs no longer adds the covers,
  mashups and other uploads it suggests beside them, unless it has
  nothing else left (#90).
- MixMusic starts again on Linux x64. 0.5.6's x64 downloads, the .deb, the
  .rpm, the AppImage and the archive, asked for a system loader that only
  NixOS has, so they didn't start on other systems. A copy that updated
  itself to 0.5.6 can't update on its own: install 0.5.7 from the release
  page, or run install.sh again. Your settings and library are kept (#166).

## [0.5.6] - 2026-11-02

Zoom makes the whole interface larger or smaller, from 80% to 200%
(#106). YouTube Music tracks start in a moment (#69), play at an even
loudness (#83), and play when YouTube has them only in AAC (#120). When
the network drops, a song waits for it rather than MixMusic skipping
songs (#91). MixMusic has a new icon, shows what plays on Discord with
nothing to set up, and is under the MIT license or the GPL 3.0.
MixMusic 0.3.0 and later offer this version in Settings › About.

### Added

- The main window's title names the track that plays, for the taskbar,
  the window switcher and screen readers, and starts with "Paused:" while
  it's paused. Turn off "Show what plays in the window title" in
  Settings › Desktop to keep it to MixMusic's name (#105).
- Covers you saw are kept on disk, up to 256 MB, so they show at once at
  the next start, even offline. Settings › Playback says how many are
  kept, under the offline cache, and clears them (#73).
- Even loudness, in Settings › Playback and on by default: loud YouTube
  Music tracks are turned down to one level from their first note, from
  YouTube's own measure of each, so none jumps out. Quiet recordings keep
  their level. Loud masters are common, and play 4 to 7 dB quieter than
  before: turn up your system's volume, or turn Even loudness off, if they
  sound too quiet now. Once measured, tracks keep their level offline too,
  from the cache. Spotify tracks that Spotify plays keep Spotify's own
  loudness (#83).
- Zoom makes everything in MixMusic larger or smaller at once, from 80% to
  200%: text, icons, buttons, rows and artwork, drawn sharp at the new size.
  Ctrl+= (or Ctrl+Shift+=) zooms in, Ctrl+- zooms out and Ctrl+0 goes back
  to 100%, or ⌘ on macOS. The keys are in the command palette and Settings ›
  Shortcuts, where you can change them, and macOS's View menu has Zoom In,
  Zoom Out and Actual Size. Settings › Appearance has a Zoom select above
  Text size. Each change shows a toast with a reset button. The mini player
  zooms too, and its window grows and shrinks with it. A window too small
  for the zoom you chose zooms only as far as it has room for, and says so
  (#106).
- For developers: MixMusic's audio code is in Go packages anyone can
  import, documented on pkg.go.dev: an Opus decoder (`opus`), an AAC-LC
  decoder (`aac`), the audio of WebM and MP4 files (`webm`, `mp4`),
  sample rate conversion (`resample`), synced lyrics from LRCLIB
  (`lyrics`) and MixMusic's logo (`resources`).
- For developers: with Nix, `nix build` builds MixMusic for Linux from
  source, and `nix develop` gives the tools releases are built with, at
  the versions `flake.lock` pins. Releases are built that way and
  published with GoReleaser.

### Changed

- A new icon: two pink rings and a play button on black, in the app, the
  tray, the website and the README.
- MixMusic is dual-licensed: use it under the MIT license, as before, or
  under the GNU General Public License, version 3, whichever you prefer.
  Settings › About says so.
- Your Discord profile shows what plays without setting anything up:
  MixMusic has its own Discord application now, so you no longer create
  one and paste its ID. It is on unless you turn off Show what plays on
  Discord in Settings › Desktop, where you can still paste the ID of an
  application of yours to show its name. If you had set up your own
  application and turned it off, it stays off.
- Discord's member list says "Listening to MixMusic" rather than the
  artists, for Spotify and YouTube Music tracks alike; your profile still
  shows the title, the artists and the artwork. Discord's own Spotify
  status comes from your Discord account's link to Spotify: to show only
  MixMusic, turn off Display Spotify as your status in Discord's
  Connections.
- The Windows installer offers to close a running MixMusic before it
  upgrades it, and stops one that keeps running in the tray.
- When the network drops, a song waits for it and plays on from where it
  stopped once it's back, rather than MixMusic skipping songs until three
  in a row failed. The player bar says that it waits for the network,
  and the play button chooses whether the song plays then. Songs whose
  audio MixMusic holds, in the offline cache or found shortly before,
  still play meanwhile, and at the end of the queue the radio waits too
  (#91).
- MixMusic pauses as the computer goes to sleep, and stays paused when it
  wakes, ready where it was; a Spotify Connect device elsewhere plays on
  (#91).
- The volume slider has even steps of loudness: each tenth of it is 6 dB,
  and one press of up or down is about 3 dB at every level down to -40 dB,
  where it used to jump 6 dB or more near the quiet end. Your volume sounds
  as before; the slider shows it further right. Spotify played in MixMusic
  follows the same curve, and Spotify Connect devices get the same
  percentage as before for the same loudness. A plugin that sets a fixed
  volume with `api.player.setVolume()` gets that position's new loudness
  (#82).
- Data saver plays the original audio of the few videos that also come in
  YouTube's stable-volume version, which is no smaller and squeezes the
  sound (#83).
- Plugins are written in TypeScript: the community's sleep timer and
  spectrum, and the plugin API itself, which the type checker now holds to
  the types of `sdk/index.d.ts`. MixMusic still runs the JavaScript they
  compile to, so every plugin, and every installed version, works as
  before. The plugin docs show how to write and compile one.

### Fixed

- On macOS 26 and 27, macOS no longer runs an AutoFill helper for
  MixMusic's windows, which took CPU and could stall scrolling (#85).
- On macOS, Cmd+Q, the Dock's Quit and the tray menu's Quit end MixMusic
  even when a restart, as after an update, left it running without a
  window (#86). The restart that installs this version still runs the old
  version's code.
- On Windows, a frame the screen never takes no longer holds up MixMusic
  for a second (#87).
- On macOS, closing the window in full screen with "Close to the tray"
  on no longer leaves an empty, black Space: the window leaves full
  screen, then hides in the tray, and comes back in full screen (#84).
- After a restart, a queue of more than 500 tracks comes back on the
  track that was playing, where it was, with what comes up after it.
  MixMusic kept the queue's first 500 tracks, and when the track playing
  was past them it came back on the 500th, at the other track's place;
  it now keeps the 500 tracks around the one playing (#88).
- Changes to the queue made while a song is paused, or before anything
  plays after a start, are kept when MixMusic quits, as are the changes
  made right before quitting: the queue, where the song was, the volume
  and the colours of Settings › Appearance. This holds when Windows
  shuts down, restarts or signs out too (#89).
- Shuffle mixes in the tracks before the one playing that haven't played
  yet, as when you start an album or a playlist from one of its tracks:
  it left them out, and with Repeat all they played in the list's order.
  The track playing then comes first, so Previous starts it again. Your
  own tracks stay ahead of the radio's when you shuffle, and turning
  shuffle off puts the tracks you added with Play next or Add to queue
  back where you added them, after a restart too (#95).
- After a restart, the radio's tracks keep their "radio" mark in up
  next, and Add to queue still puts tracks before them (#95).
- YouTube Music tracks start in a moment, rather than several seconds
  after you press play: MixMusic asks YouTube for a track's audio itself,
  and runs yt-dlp only for the tracks YouTube won't give it that way, such
  as those made for children. The next track is found a second into the
  one playing, so skipping ahead is quick too (#69).
- A song whose audio stops arriving partway through, as when the
  connection drops or is slow, loads again where it was up to three
  times, waiting a little longer each time, rather than skipping to the
  next song the second time it happens. The play button shows that it
  loads meanwhile, a song paused stays paused, and the song has all its
  tries again once it plays on for ten seconds, or when it plays again
  with Repeat: one or Previous (#101).
- When three songs in a row can't play, MixMusic stops again rather than
  stepping through the rest of the queue (#101).
- A song whose audio stops coming, as when the connection drops, connects
  again after 15 seconds without a byte rather than two minutes, and
  keeps trying for two minutes, playing on as soon as the network
  answers. A slow connection no longer cuts off a long song's download
  every two minutes (#100).
- A song whose audio stops coming in its last second ends there, rather
  than pausing to load that moment again, or showing an error for a song
  that had all but finished, and Repeat: one plays it again (#94).
- A cover that fails to load on a flaky connection tries again within
  seconds, rather than staying grey for a minute, and the others of its
  service follow as soon as one loads. A connection that went silent is
  dropped in about half a minute. The log now says which service's
  covers failed and why (#73).
- Dialogs fit a window shorter than they are, as on a small screen at a
  large scale or with a tiling window manager: their title and buttons
  stay in view, and what lies between them scrolls. This covers the
  command palette, the update offer, and the questions MixMusic asks
  before an action, which now look like its other dialogs. The palette's
  list follows Up and Down, and the update offer opens with the focus on
  later, so a Space pressed while it shows puts it off rather than
  skipping that version (#76).
- A volume that isn't a number, from a plugin or MPRIS, is ignored. It
  used to silence MixMusic's own player until a restart, and break every
  plugin's `api.player.state()` (#82).
- Space plays or pauses after you click a tile, a switch, a chip, a link,
  the player's buttons or a track's buttons. It no longer presses what you
  clicked again, and after a search it no longer types a space into the
  search box: a one-key shortcut such as M for mute runs instead. A
  control you reach with Tab still takes Space and Enter (#98).
- On Windows, a sign-in the Credential Manager can't keep is kept
  encrypted for your Windows account, so you stay signed in after a
  restart. Sign-in files in plain text found in MixMusic's data folder,
  such as from a copy made on Linux, move into the system's credential
  store and are deleted, on Linux too once a keyring is there (#104).
- On macOS, ⌘R reaches Repeat. The View menu's Reload and Force Reload,
  which did nothing in MixMusic's windows, held the key; MixMusic's own
  View menu leaves them out (#106).
- Tracks YouTube Music has only in AAC play now. They used to load for a
  few seconds and fail, saying the audio format is not supported; the
  audio engine plays AAC itself now, as it plays every other track. Other
  tracks play as before (#120).
- The lyrics panel says "No lyrics found for this track." when a track has
  none, even while the lyrics service is too busy to look beyond its own
  database, when trying again may still find some. It says lyrics can't be
  loaded right now, with a button to try again, only when the service is
  down or out of reach, rather than an error such as "lyrics: LRCLIB
  answered HTTP 503".
- A video that also comes in 5.1 surround plays its stereo audio: MixMusic
  never picks a surround version, which it can't play yet, before it.

## [0.5.5] - 2026-10-28

Pages scroll smoothly on every system, even with thousands of liked songs
(#59). A song that loads plays rather than pausing, and Exit in the tray
menu quits MixMusic with "Close to the tray" on. MixMusic 0.3.0 and later
offer this version in Settings › About.

### Fixed

- Pages scroll smoothly (#59): liked songs, playlists, the history and
  the libraries of Spotify and YouTube Music, and the shelves of Home,
  Explore and the artists' pages. Every frame built every row and tile of
  the page, so that a list of a thousand songs scrolled at a few frames a
  second; MixMusic now builds only what is near the window, as fast for
  five thousand songs as for a hundred, and sorts and searches a list
  when it changes, not in every frame.
- A song that loads can no longer be paused, from the play button, the
  media keys or the tray: it plays once it loaded. Choosing another song
  still leaves it. The play button shows that the song loads.
- Exit, in the tray icon's menu, quits MixMusic again with "Close to the
  tray" on: it closed the window to the tray instead, and MixMusic kept
  running. Quit (Cmd+Q) on macOS did the same.

## [0.5.4] - 2026-10-24

On Linux, signing in to YouTube Music no longer closes MixMusic (#51).
MixMusic 0.3.0 and later offer this version in Settings › About.

### Fixed

- On Linux, signing in to YouTube Music no longer closes MixMusic as the
  sign-in window opens (#51). MixMusic now asks whether WebKitGTK is
  there on the thread that opens windows, where WebKit has to start.

## [0.5.3] - 2026-10-23

Signed in to Spotify, MixMusic no longer flickers between signed in and
signed out, and when Spotify refuses the sign-in, MixMusic says why
rather than that you signed in. On Linux, MixMusic no longer damages its
own memory as its first window opens. Signing in to YouTube Music can
still close MixMusic on Linux (#51): that fix is planned for 0.5.4.
MixMusic 0.3.0 and later offer this version in Settings › About.

### Fixed

- After signing in to Spotify, the library, Settings › Accounts and
  Settings › Playback no longer flicker between signed in and signed out
  (#50). When Spotify refuses the sign-in, Settings › Accounts now says
  why and offers to sign out, and MixMusic asks Spotify again a minute
  later, not several times a second.
- A Spotify sign-in that Spotify refuses, as it refuses every app whose
  owner has no Premium, no longer says "Signed in to Spotify": it tells
  Spotify's reason instead.
- On Linux, on computers with a GPU, MixMusic no longer damages its own
  memory as its first window opens, which could crash it later: it now
  uses MyGo 0.6.2.

## [0.5.2] - 2026-10-22

The arrow keys seek and change the volume with nothing to set first. On
Windows the music no longer stutters while a game or a browser keeps the
computer busy, and on Linux closing the mini player no longer crashes
MixMusic. MixMusic 0.3.0 and later offer this version in Settings › About.

### Changed

- The arrow keys seek and change the volume with no shortcut to set first:
  left and right go back and forward 10 seconds, up and down turn the
  volume up and down. They took Shift and Ctrl (⌘ on macOS) before, and a
  shortcut you set in Settings › Shortcuts stays yours. The search box
  keeps the arrows for its cursor, and sliders, lists and the stats page's
  chart keep them while they have the focus. Up and down no longer scroll
  a page line by line: the mouse wheel, Page Up and Page Down, and Home
  and End do. The mini player takes no shortcuts (#38).

### Fixed

- On Linux, closing the mini player, with its close button or with Open
  MixMusic, no longer crashes MixMusic (#37).
- The settings icon in the sidebar is a gear again, centred and as large as
  the icons beside it, where it looked like a light bulb (#40).
- On Windows, the music no longer stutters while a game or a browser keeps
  the computer busy: MixMusic's audio now goes ahead of other programs, as
  the audio of browsers and other players does.

## [0.5.1] - 2026-10-22

A track no longer fails now and then with "YouTube refused to send its
audio", only to play when you try it again, and a copy built on a Mac for
its own processor installs new versions again. MixMusic 0.3.0 and later
offer this version in Settings › About.

### Fixed

- A track no longer fails now and then with "YouTube refused to send its
  audio". YouTube sends a track's audio only a few seconds after it gave
  out its address, and MixMusic asked at once, then again at a new
  address, refused as well. It now waits until the moment yt-dlp tells, so
  a track MixMusic hadn't looked up ahead starts a few seconds later
  instead.
- A copy of MixMusic built on a Mac for that Mac's processor, as
  `bun run build` makes it there, installs new versions again: it asked for
  an update file that releases did not publish, and failed with a 404.
  Releases publish it now, and check before they publish that every app
  finds its update (#33, #34).

## [0.5.0] - 2026-10-22

MixMusic draws its own interface, and plays through an audio engine of its
own, without the webview it ran in: it takes far less memory. Spotify plays
in MixMusic itself on Windows, with no Spotify app open, plugins move to a
new API, and a new version asks to install in a pop-up. Spotify Connect no
longer shows a track paused while your device plays it, and goes on to the
next track.

Four new themes join the others, a search says how many times each song
played, and on Windows the media flyout and the taskbar's thumbnail control
what plays. MixMusic 0.3.0 and later offer this version in Settings ›
About. The queue of 0.4.0, which its webview kept, doesn't come along: the
player starts on an empty queue once, and your library, mixes and settings
stay.

### Added

- MixMusic draws its interface itself, on the GPU: every page, the player
  bar, the queue and lyrics, the mini player and the command palette, in
  every theme. The built-in themes' effects come along: Mix's tile
  textures, Aurora's drifting lights and frosted glass, Sakura's petals,
  and Terminal's scanlines, glow and phosphor-green artwork (#4).
- MixMusic's own audio engine: it decodes the audio of YouTube Music itself
  and plays it on your audio device, with the sound the webview gave it:
  the equalizer, crossfades, volume levelling and the visualizer work as
  before. It shows what plays in the system's media controls, which the
  media keys and headphones reach as before: Windows' media flyout, with
  the artwork, the buttons and the seek bar, Now Playing on macOS, and the
  desktop's player controls on Linux.
- On Windows, the thumbnail of MixMusic's taskbar button has previous, play
  or pause, and next buttons, as other music players have (#13).
- Spotify plays in MixMusic itself, on Windows: choose in mixmusic, from
  spotify in Settings › Playback. MixMusic plays at Spotify's own quality,
  with no Spotify app open, and shows among your Spotify devices while it
  plays. It needs Spotify Premium; new installs on Windows play Spotify
  tracks this way. Sign in to Spotify again once, for Spotify to let
  MixMusic play.
- Plugins of a new API, 2: each runs in a JavaScript engine of MixMusic's
  own, and adds pages, widgets, sidebar items, track actions and commands,
  made of elements MixMusic draws in your theme and of canvases the plugin
  draws on. The community's sleep timer and spectrum are updated for it,
  and docs/plugins.md tells how to move a plugin.
- Settings › About shows the licenses of the code and the faces MixMusic
  includes: libopus, Chromium, Selawik and Quicksand.
- A new version asks to install in a pop-up, unless MixMusic installs
  updates without asking. Later asks again at the next start, skip this
  version at the next version. Copies that cannot replace themselves, the
  .deb, the .rpm and the AppImage, offer the new version's download there.
- Copy link in the menus of albums, playlists and artists, on their pages
  and their tiles, as tracks have it.
- Four new themes. Greenroom: charcoal and one jade light, its ground
  washed down from the top in the colour of the cover playing (#8).
  Glasshouse: white glass and a rose-red accent, the cover's colours
  glowing under translucent panels (#7). Anime: summer-sky blues and cel
  colours, speed lines that burst as each track starts, and manga
  screentone (#7). Mochi: kawaii candy pastels in a round face, with
  sparkles drifting up (#7).
- A search's songs say how many times each played on YouTube Music, or
  how many views a video has: "1.2B plays", "905M views", so that the
  original stands out of the covers. Spotify gives apps no such count.

### Changed

- Themes set the colors, fonts and corners MixMusic draws everything with.
  Themes made for the web interface still load, without their stylesheet
  and options, which nothing draws now. The labels of the sidebar take a
  theme's own face too, as Terminal's monospaced one.
- On Linux, MixMusic plays through PulseAudio, which PipeWire serves too,
  or ALSA, and no longer needs GStreamer; WebKitGTK is needed only to sign
  in to YouTube Music.
- MixMusic looks for a new version at start and every few hours, no longer
  once a day. Copies that cannot replace themselves look too, and Settings ›
  About turns that off.
- A Spotify track that plays from YouTube Music instead says why once, not
  at every track.
- On Windows and Linux, the main window has the system's own title bar and
  buttons, as asked in #6. On macOS, the traffic lights stay over the
  window.

### Removed

- The web interface. MixMusic opens a webview only for Google's sign-in to
  YouTube Music and, on Windows, for Spotify's player.
- Your own CSS, in Settings › Appearance.
- Plugins made for the web interface: they no longer run, as Settings ›
  Plugins says, until their authors move them to the new API.
- A track YouTube serves without Opus audio, which is rare, no longer plays:
  the webview played those.

### Fixed

- MixMusic no longer opens on a black window for up to 40 seconds when
  Spotify or YouTube Music is slow to answer: it shows at once, and the
  names of your accounts follow.
- On Spotify Connect, a track no longer shows paused while your device plays
  it: MixMusic took Spotify's late reports, and the copy of a track Spotify
  plays in your country, for someone else playing on the device.
- On Spotify Connect, the next track plays when one ends, where MixMusic
  waited on the track that ended.
- A Spotify device that takes a track but waits, paused, is told once more to
  play it.
- Skipping a track in its last seconds on Spotify Connect no longer skips the
  next one too.
- Moving through a Spotify track before it plays, as after a restart, no
  longer starts it on your device behind MixMusic's back.
- The title bar and its buttons are light or dark as the theme you wear
  is: on a light theme while the computer was dark, the buttons showed
  white on white.
- On a screen smaller than the window, as a laptop's, the window opens
  fitting it, where its title bar and buttons were above the screen, out
  of reach (#6). A window the last run left there comes back within it.
- A link you copy is no longer MixMusic's own address, as
  mygo://localhost/…, which opens nothing: Copy link copies the link on
  YouTube Music or Spotify, which anyone can open (#15).
- Choosing another track stops the one that plays at once. It played on
  under the new track's title, artwork and lyrics while MixMusic found the
  new track's audio, which can take a while on macOS, and for good when
  that failed.
- When Spotify refuses the account after you sign in, Settings › Accounts
  says why and what to do, where it showed only "spotify: HTTP 403": the
  account isn't one of your app's users, to add under Users Management in
  its settings, or the app's owner has no Spotify Premium, which Spotify
  asks of apps in development mode since February 2026. The steps to
  connect Spotify ask for both beforehand, and a refused sign-in can be
  signed out of.
- The visualizer of the now playing page, and the analyser plugins read,
  as the spectrum, move for Spotify tracks too, on Windows: MixMusic hears
  Spotify where it plays on this computer, in MixMusic or in the Spotify
  app on Spotify Connect, through Windows' process loopback, which hears
  one app's audio and never records it. Where MixMusic can't hear the
  track, as on another device, the visualizer shows nothing, not a flat
  line.

## [0.4.0] - 2026-10-20

MixMusic tells you when a yt-dlp you installed yourself is out of date,
how to update it, and offers its own, which stays up to date. MixMusic
0.3.0 and later offer this version in Settings › About.

### Added

- When the yt-dlp MixMusic runs is your own, as from winget, Homebrew or
  pip, and older than the latest release, Home and Settings › Playback say
  so. They give the command that updates it, when its folder tells how you
  installed it, and offer MixMusic's own yt-dlp, which stays up to date.
  A report of a problem says when yt-dlp is out of date.

## [0.3.2] - 2026-10-20

A track whose audio fails to load says why, and stops the queue only when
three in a row cannot play. MixMusic 0.3.0 and 0.3.1 offer this version in
Settings › About.

### Fixed

- A track whose audio fails to load says why, such as YouTube refusing it
  or its servers out of reach, instead of "the audio format is not
  supported", and the log keeps the reason. It counts as one track that
  could not play, not two or three, so the queue no longer stops at the
  first.

## [0.3.1] - 2026-10-20

Discord shows what you play on Windows, which it never did. MixMusic 0.3.0
offers this version in Settings › About.

### Fixed

- On Windows, your Discord profile shows what plays once you turn it on and
  paste your application ID: MixMusic looked for Discord in the wrong place,
  found it not running, and said nothing.

## [0.3.0] - 2026-10-20

Playlists of your own and a brand channel on YouTube Music, an About page
that shows the newest version and installs it, and downloads for more
systems. Signing in to YouTube Music no longer freezes MixMusic, and the
name of every page fits the window, with all of its sections. Copies of
0.2.0 from an installer or install.sh offer to update to this version;
install the .deb by hand.

### Added

- Make playlists on YouTube Music, from the library or from a track's or a
  list's menu, add tracks of either service to them, and take tracks out of
  your own playlists.
- Use YouTube Music as a brand channel of your account, with its own home
  feed, library and likes, chosen in Settings › Accounts.
- What you play joins your YouTube Music history, which its home and its
  radios are made from; a switch in Settings › Accounts turns it off.
- A log of what goes wrong, without your sign-ins, and the report of a
  crash, which the next start offers to send. Settings › About opens the
  logs folder, and reports a problem with the version and setup filled in.
- Going back or forward returns to where the page was scrolled.
- Downloads for more systems: a portable zip for Windows, an RPM package
  for Fedora and openSUSE, and an AppImage for any Linux.
- Settings › About shows the newest version. A copy that updates itself
  installs it there, with its progress, and restarts into it; the `.deb`,
  the `.rpm` and the AppImage download their own file of it.

### Changed

- The name of a page and its sections shrink to fit the window, and a long
  name, such as a search, an album or a playlist, wraps, instead of running
  off the edge: every section of Settings shows, About included. Tiles,
  empty pages and settings follow the room the side panels leave too.
- Tracks play signed out also when you signed in to YouTube Music: with your
  session, yt-dlp found fewer streams, often none it could play. No file
  keeps a copy of the session for it any more, and the audio quality of
  your account no longer applies.
- MixMusic updates the yt-dlp it installed, once a day.
- Discord's member list shows the artists you listen to, instead of
  MixMusic.
- The Debian package installs the libraries of the tray icon and of the
  keyring.

### Fixed

- Signing in to YouTube Music no longer leaves a blank window and freezes
  MixMusic, its search included, once Google sends the window back to
  YouTube Music, which it does at once when it remembers you.
- Home shows all of its shelves, not only those YouTube sends first.
- Your saved playlists, albums and artists of YouTube Music show in full,
  not only their first page.
- Opened from the Finder, the Dock or a desktop menu, MixMusic finds yt-dlp
  and Deno, Node.js or Bun installed with Homebrew, or by Deno's and Bun's
  own installers.
- When YouTube Music ends your session, MixMusic says so and asks you to
  sign in again, instead of showing an empty library.
- A track that cannot play says why in plain words, such as being not
  available in your country, instead of yt-dlp's message.
- The radio skips other uploads, and the music videos, of songs already in
  the queue.
- After three tracks in a row that cannot play, the queue stops instead of
  skipping through all of it, and a last track that cannot play still
  starts the radio.
- On macOS, a click on the Dock icon shows the window closed to the tray.
- Discord shows what plays from its Canary build, and from Vesktop,
  installed with Flatpak.

## [0.2.0] - 2026-10-19

Your own YouTube Music in MixMusic, an explore page, Last.fm and Discord, and
updates that install themselves. MixMusic 0.1.0 cannot update itself, so
install this version by hand once; the versions after it come to the app.

### Added

- Sign in to YouTube Music, in a window showing Google's own page: your home
  feed and library (liked songs, playlists, albums, artists), likes that reach
  YouTube Music, and the audio quality of your account.
- Save albums and playlists, and follow artists, on their service, YouTube
  Music or Spotify, from their pages.
- Explore: new albums and singles, trending songs, the charts, and moods and
  genres, each with its playlists.
- Related songs, playlists and artists at the foot of the now playing page.
- Scrobbling to Last.fm, with your own API account; plays sent later when
  offline, and a switch to pause it.
- What plays on your Discord profile, with the artwork and the time left.
- Updates: MixMusic checks the latest release once a day and installs it when
  you agree, or by itself if you choose.
- Change the keys of every command, plugins' too, in Settings › Shortcuts.
- Follow the computer's light or dark mode with a theme for each.
- The minutes listened day by day on the stats page, also as a table.
- Search inside a playlist, a mix or the liked songs, and sort them by title,
  artist or length.
- Show synced lyrics as plain text.

### Changed

- Home shows YouTube Music's home feed; what was its explore page moved to
  Explore.

## [0.1.0] - 2026-10-19

The first release of **MixMusic**: Spotify and YouTube Music in one desktop
player, for macOS, Windows and Linux.

### Added

- Search YouTube Music and Spotify at once, with search suggestions.
- One queue for tracks of both services: shuffle, repeat, crossfade, and a
  radio carrying on when the queue runs out.
- Spotify tracks on Spotify Connect, or from their recording on YouTube
  Music, without Premium.
- Home shelves of both services and of your own listening; album, artist and
  playlist pages.
- Liked songs and mixes holding tracks of every service; import of a
  playlist into a mix; history and listening stats.
- Synced lyrics, a visualizer, a 10-band equalizer, volume levelling and an
  offline cache of played tracks.
- The tray, media keys, notifications, a mini player, start at login and
  `mixmusic://` links.
- Six themes, theme options, an accent following the artwork, your own CSS,
  and plugins with a typed API.
- A marketplace of community themes and plugins.
- Apps for macOS 12 and later (Apple silicon and Intel), Windows 10 and 11,
  and Linux, on x64 and Arm64.

[Unreleased]: https://github.com/mixyun/mixyun/compare/v1.0.0-beta.1...HEAD
[1.0.0-beta.1]: https://github.com/mixyun/mixyun/compare/v0.9.1...v1.0.0-beta.1
[0.9.1]: https://github.com/mixyun/mixyun/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/mixyun/mixyun/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/mixyun/mixyun/compare/v0.7.4...v0.8.0
[0.7.4]: https://github.com/fzn0x/mixmusic/compare/v0.7.2...v0.7.4
[0.7.2]: https://github.com/fzn0x/mixmusic/compare/v0.7.1...v0.7.2
[0.7.1]: https://github.com/fzn0x/mixmusic/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/fzn0x/mixmusic/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/fzn0x/mixmusic/compare/v0.5.11...v0.6.0
[0.5.11]: https://github.com/fzn0x/mixmusic/compare/v0.5.10...v0.5.11
[0.5.10]: https://github.com/fzn0x/mixmusic/compare/v0.5.9...v0.5.10
[0.5.9]: https://github.com/fzn0x/mixmusic/compare/v0.5.8...v0.5.9
[0.5.8]: https://github.com/fzn0x/mixmusic/compare/v0.5.7...v0.5.8
[0.5.7]: https://github.com/fzn0x/mixmusic/compare/v0.5.6...v0.5.7
[0.5.6]: https://github.com/fzn0x/mixmusic/compare/v0.5.5...v0.5.6
[0.5.5]: https://github.com/fzn0x/mixmusic/compare/v0.5.4...v0.5.5
[0.5.4]: https://github.com/fzn0x/mixmusic/compare/v0.5.3...v0.5.4
[0.5.3]: https://github.com/fzn0x/mixmusic/compare/v0.5.2...v0.5.3
[0.5.2]: https://github.com/fzn0x/mixmusic/compare/v0.5.1...v0.5.2
[0.5.1]: https://github.com/fzn0x/mixmusic/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/fzn0x/mixmusic/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/fzn0x/mixmusic/compare/v0.3.2...v0.4.0
[0.3.2]: https://github.com/fzn0x/mixmusic/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/fzn0x/mixmusic/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/fzn0x/mixmusic/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/fzn0x/mixmusic/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/fzn0x/mixmusic/releases/tag/v0.1.0
