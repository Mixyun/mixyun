# Phones and tablets

MixYun is coming to Android phones (#63), ported from MixYun's support
for phones, through [MyGo's support for phones](https://github.com/egoist/mygo/blob/main/docs/mobile/README.md):
the same Go code and the same windows, which MyGo draws with the GPU there
too. #63 lists the batches still to port. This page says how MixYun builds
for them, and what its code does there.

MixYun ships Android phones alone for now: iPhone, iPad, tablets and TV
are decided later (#63). The code MixYun wrote for iOS stays where it
is part of a package phones share, as the Swift half of
`internal/phoneaudio`, which MyGo generates with the Kotlin half, and the
`ios` section of `mygo.config.ts`; CI builds no iOS app, and the
paragraphs below about iOS say what MixYun does there.

## Building

- **Android**: the Android SDK, its NDK and a JDK from 17 on, on any
  system. `bun run build -- -platform android/arm64` builds an APK for
  phones and tablets, `android/arm` one for 32-bit Arm, `android/amd64`
  one for the emulator, and `android` one of all three, each signed with
  the debug key, as `build/android/mixyun-<version>.apk`. Android knows
  the app as `app.mixyun` (`android.identifier`).
  Android builds use `scripts/mygo.mjs` to give MyGo's OpenGL renderer,
  software renderer and hit tests MyGo's continuous corners. OpenGL ES
  shares the curves, antialiasing and shadows from MyGo's Vulkan shader.
  The build uses a temporary Go workspace and a private copy of
  the pinned MyGo module. Review the geometry changes on MyGo upgrades.
- **iPhone and iPad**: a Mac with Xcode. `bun run build -- -platform
  ios/simulator` builds the app for the simulator, which
  `xcrun simctl install booted build/ios-simulator/MixYun.app` installs.
  A device needs a provisioning profile, as MyGo's docs say.

`bunx mygo doctor` says which of these tools a computer has, and how to get
those it lacks.

Go links for phones with their own C compilers (cgo): the NDK's clang, and
Xcode's. So only CI's job **Android** compiles MixYun for them, on every
pull request, on Ubuntu, with the runner's SDK. Its APKs are the run's
`android` artifact, for testers. The job then opens MixYun in Android's
emulator, from a build that takes MyGo's automation plugin (`e2e.go`, with
`-debug`): `.github/scripts/phone-check.sh` reads
its main window as a screen reader does, and its log, and the run keeps a
screenshot (the `android-screenshot` artifact). Android's emulator then
plays a song of the phone's own music. The runner's emulator draws
with a software GPU, which at times crashes the emulator, or Android's
system server: `android-check.sh` tells that apart from a failure of
MixYun's, and the job runs the check once more on a new emulator.
`android-check.sh` checks
the phone's media session (#888): it shows the song, playing, from a
service in the foreground, with its notification, whose screenshot the
artifact keeps too, pauses and plays again as Android's media keys ask,
and plays on with the screen off and Android idle (Doze). On a computer without
those compilers, `CGO_ENABLED=1 GOOS=android go list -deps ./...`, and the
same with `GOOS=ios`, check the files each build takes, without compiling
them.

## Releases

Each release has four APKs for phones and tablets (#1012), with every
chip's code or one chip's, as Android names them:
`mixyun-<version>-android.apk`, of all three, for whoever doesn't know
their phone's chip; `-arm64-v8a.apk`, which nearly every phone since 2017
takes; `-armeabi-v7a.apk`, for 32-bit Arm; and `-x86_64.apk`, for
Chromebooks and the emulator. release.yml's Android job builds them, and
signs each with MixYun's upload key, the `ANDROID_KEYSTORE`
secret (CONTRIBUTING.md). Every APK must be signed with that key: Android
installs an update signed otherwise only once the user uninstalls the app,
and its data with it. So without the key the release has no APK, rather
than one of the debug key, and an APK of CI's, signed with a runner's
debug key, must be uninstalled before a release's installs. Android orders
updates by the version code, from the version: 0.5.13 is 513. Google
Play, and a download for iPhones, aren't part of 0.5.13: iPhone users
build from source.

A copy of the release's APK tells when a new version is out (#906): its
kind is `android` (`kindOf`), and Settings › About and the update's offer
give the new version's APK to download: the one of the ABI this copy
runs as (`releaseFile`), or else the one of every ABI (`anyChipFile`).
The browser downloads it, and Android installs it over this copy, which
the same key signs. MyGo's updater does nothing on phones, so nothing
installs by itself. An iPhone's copy, built
from the source, is of the kind `ios`: it looks for no new version, and
About shows no row of one (`noReleases`).

## Build constraints

Go's `ios` satisfies the `darwin` build tag and `_darwin.go` names, and
`android` satisfies `linux`. So a file for macOS alone says `!ios`, a file
for desktop Linux says `!android`, and its `_other.go` counterpart takes
the phone:

| On a computer | Its counterpart on phones |
|---|---|
| `internal/audio/output`: `output_darwin`, `devices_darwin`, `tap_darwin`, `output_linux`, `devices_linux` | `output_phone`, through `internal/phoneaudio`, and `loopback_other` |
| `internal/nowplaying`: `nowplaying_darwin`, `nowplaying_linux` | `nowplaying_other` |
| `internal/keypad`: `keypad_linux` | `keypad_other` |
| `internal/portal`: `background_linux` | `background_other` |
| `internal/app`: `processes_darwin`, with a private call of libSystem, which App Review turns down | `processes_other` |
| `internal/localfiles`: `watch_darwin`, with FSEvents | `watch_other` |
| `internal/diag`: `memory_darwin` | `memory_other` |
| `cmd/mixyun`: `notch_darwin` | `notch_other` |

Their tests take the same constraints. Phones keep `watch_linux`, as
Android has inotify, `memory_linux`, which reads `/proc/self/statm`, and the
files for `unix`, whose calls phones have too.

## In the code

`runtime.GOOS` is `ios` on iPhone and iPad, and `android` on Android, so a
check for `darwin` or `linux` never takes a phone. `app.OnPhone()`
(`internal/app/phone.go`) tells whether MixYun runs on a phone or a
tablet, for the windows to leave out what belongs to computers; tests set
`onPhone` to try what phones show.

On a phone, MixYun starts without what belongs to computers (#885):

- `App.Start` adds no tray, nor asks to play on in it, attaches no
  taskbar buttons, and keeps no yt-dlp current. `hotkeys` gives no global
  shortcuts, and `applyMediaKeys` registers no media keys: the lock
  screen and headphones control the player there.
- The mini player and the player around the notch don't open, nor do
  MixYun's own floating lyrics, whose system glass (`mygo.VibrancyGlass`)
  Android lacks, or the player above Windows' taskbar lyrics: a phone
  shows one window, which fills its screen, and the player bar has no
  floating window button.
- Phones know `mixyun://` links from `urlSchemes` in `mygo.config.ts`
  as the app installs (`registersScheme`), and start it with no command
  line, so `main` skips `--mcp`, `--allow-firewall` and the player's
  commands.
- The firewall (`firewall.Supported`), the Flatpak portal (`inFlatpak`),
  macOS's menu bar and the keypad's + leave phones out by themselves.
- The downloads go in the app's own data folder (`defaultDownloadsDir`):
  Application Support on iOS, the app's files on Android, never the cache,
  which the system clears. They wait for Wi-Fi at first (upstream #905):
  a phone's mobile data is a metered connection to MyGo (`mygo.Network`),
  which the downloads wait out unless `DownloadOnMetered` lets them, and
  the setting says mobile data there.

MyGo's single instance lock takes a Unix socket in the temporary folder,
with a lock file beside it. Android's is the app's cache, where it works as
on Linux. An iPhone app's folder has too long a path for a socket, so MyGo
takes `/tmp`, which the sandbox refuses: MixYun then runs as the only
instance, as an iPhone app always is. The simulator's `/tmp` is the Mac's,
which every simulator shares.

Phones end an app that keeps too much memory, and their users watch the
battery (#907). As the system runs short of memory (`mygo.App.OnMemoryWarning`),
the windows let go of the artwork the last frame didn't show and of the
GIFs of covers it didn't build (`freeMemory`, `memory.go`), and the app of
the results it keeps of what it asked for (`internal/app/memory.go`); MyGo
then drops its own caches, as of laid-out text, and the garbage collector
returns what it can. What shows stays, and what showed before loads again
from the disk as it shows again. Phones draw no blur of what shows under the
dialogs and panels, nor the glow of Terminal's titles (`phoneEffects`): a
blur costs the GPU about three times a frame, and a large one 130 MB
(#764). The visualizer pauses with the screen off by itself: it asks the
engine for its bars as a frame paints, and no frame paints then.
`MYGO_FRAME_STATS=1`, in the environment of an e2e build's launch, has MyGo
log what each frame costs on a phone.

Phones run no yt-dlp: iOS runs no other program, and Android none an app
downloaded (#887). There `tools.Manager.Phone` is set: `YTDLP` returns
`tools.ErrPhone`, which is `ErrNoYTDLP` too, `JSRuntime` finds none, and
nothing installs or updates. The resolver finds every stream through
YouTube's player API (`Direct`), and a track that API doesn't give, as a
video made for children, fails with `ErrPhone`, which the windows tell as
a track that can't play on phones yet, and the downloads as one that
can't download there yet. Asking as the account and 5.1 surround take
yt-dlp, so phones turn them off, whatever the settings say, and hide
their rows, the tools' group of Settings › Playback, and Home's word of
a yt-dlp to install.

Data saver on mobile data (#914, `SaverOnMetered`), a switch of a phone's
Settings › Playback, off at first, has the streams and the picture of
music videos take data saver's quality while the connection is metered,
as MyGo's `Network` tells it, whatever Quality says (`streamQuality`): the
resolver's quality follows the settings (`apply`) and the network
(`setMetered`). The moving covers' clips wait out a metered connection
already.

Spotify's sign-in through the developer API (#899) opens Spotify's page in
a window of MixYun on a phone (`internal/app/spotifyphone.go`), not in the
browser, which would take the user out of MixYun, and would land
Spotify's way back, its redirect to `http://127.0.0.1:47823/callback`, in
the browser. The window's `OnWillNavigate` catches that redirect as it
starts, cancels it, and hands it to the listener of `spotify.Auth.Login`
over the loopback, with no proxy: the window never loads the page, whose
plain HTTP a phone's web view may refuse. Closing the window first ends
the sign-in at once. Spotify tracks play on Spotify Connect there, as on
Linux: only Windows and macOS decrypt them in MixYun.

Phones don't relaunch an app. `mygo.App.Relaunch` and `Quit` stop MyGo's
loop there, and MixYun shows nothing until the system ends it. Relaunch
then starts the process's executable again, which iOS refuses, and which
on Android is the system's `app_process`, not MixYun. So nothing on a
phone may offer a restart. Settings › Cloud sync uses the system file
picker for ZIP backups and stages a restore for the next cold launch.

Share sends through the system's share sheet on a phone or a tablet
(#911, `mygo.Share`): in the menu of a song, an album or a playlist, Share
link… opens it with the link, where a computer copies it, and Share
image… with the card's PNG, which MixYun draws into the temporary folder
(`sendCard`), where a computer asks where to save it (`keepCard`). The
sheet saves the image, or sends it on. The lyrics' lines and the recap
share their images the same way, and a phone's user taps the lines to
share.

Phones leave out the settings and commands of what belongs to computers
(#893). Settings has no On the desktop section (`shownSettingsTabs`), so
neither shows nor finds the tray, the notch, a window kept on top,
Discord's status, the overlay, the remote control,
the firewall, or settings.json, and has no AI assistants section; About
resets the settings instead. Shortcuts lists no global ones, and the
command palette no mini player, window on top, settings.json or backups
(`computerCommands`). The player bar has no cast button. A phone
shows no app's folders, so no row opens the downloads', the offline
cache's, the themes', the plugins' or the logs' folder, nor picks another
(`opensFolders`). Where a computer shows a file in its file manager, a
phone shares it: `Shell.ShowItemInFolder` opens the share sheet there, and
the item says Share.

A row of the settings in a window narrower than 600 DIPs puts its control
under its title and description, at its start, and they take the row's
width (#978, `settingRow`): beside them, a select or a few buttons left
a column a few words wide, as the language's description over twelve
lines at 390. The row wraps, its text growing from no width to at least
three quarters of it, so a control that fits beside those three quarters,
as one switch does, stays beside the title, as phones' settings keep
their switches. A wider window lays the rows out as before.

A finger has no double click and no pointer to hover (#891). On a phone
or a tablet, a tap on a track's row plays it, and a long press opens its
menu, as MyGo opens context menus, with Select, which starts picking
tracks; while tracks are picked a tap picks. Each row's menu button always
shows, and so does the play circle of each tile that plays: the queue's
buttons of a song's tile stay in its menu. A page pulls to refresh with
MyGo's `PullToRefresh` (`touchPull`), the system's own indicator, in place
of the strip a wheel or a touchpad pulls on computers.

A tick plays under the finger (#910, `haptics.go`), through MyGo's
`Haptics`: UIKit's feedback generators on iOS and Android's haptic
constants, as the user's settings allow. A track liked plays a light
impact, and one no longer liked, or a row of the queue that drops in its
new place, a selection's tick. iPads have no haptics, and computers play
nothing (`tick`).

A phone never quits an app either: the user leaves it, and the system may
end it in the background without a word, so that the handlers of a quit
never run (#886). MyGo tells the app's going to the background as the
computer's sleep (`Power.OnSuspend`), on the main thread, and there
`SavePending` (`internal/app/flush.go`, `lifecycle.go`) saves at once what
waits a moment to be saved: what the windows hold back, the queue and the
volume, the downloads' index, where episodes were left and the settings.
It saves as a computer goes to sleep too. Plugins keep running so QR
sign-in can finish while the user switches apps. Quitting stops the
plugins and the settings watcher and runs the backup configured for quit.
MyGo also asks what to keep as the app goes to the background
(`App.OnSaveState`): the main window keeps the page it shows and how far
it scrolled (`place.go`). The next start gets them back
(`App.RestoredState`) if the system ended MixYun there. Android tells
when the user meant to leave, which gives nothing back; iOS can't tell,
so an app the user swiped away from the background comes back too. The
page shows, and scrolls as far once it loaded as far, unless the user
scrolled first. Desktops never ask.

A window narrower than 600 DIPs, a phone's or an iPad's in Slide Over,
takes the phone's layout (#889, `phoneshell.go`). The width decides, as
MyGo tells no phone from a tablet, and a window that widens takes the
computer's layout again, on the same page. The phone's has no rail, top
bar or side panel:

- The pages take the whole width, with margins of 16 DIPs (`look.phone`
  in `layoutOf`).
- Home shows the recommendations playlist. Library > History opens with
  the Recently played playlist above the full listening history.
  The menu button and a right swipe on Home slide the page and menu
  together by half the window width. The dock stays fixed. Saved shelf order and
  visibility take precedence. The source picker filters Home independently
  of Search. Swipe the track grids horizontally to browse more songs.
- A floating mini player shows progress around the artwork. Tap the
  artwork or title to open the player, or use play/pause, next and queue.
  An empty queue with no current track leaves only the tabs.
- The now playing sheet (#890, `nowsheet.go`) fills the screen. The
  cover colours extend under both system bars. A horizontal pager switches
  between the cover and lyrics while the controls stay above the navigation
  inset. The queue opens as a second half-height `mobile.Sheet` from either
  player. Back or a downward swipe dismisses the top sheet. Navigation to
  another page and switching to a wide layout close both sheets.
  It shows the picture of the music video that plays, or the
  clip of the album that loops, in place of the cover, as the now playing
  page does (`sheetSleeve`, #904), under the box that keeps the finger
  from the page and opens the track's menu. The picture's page may play
  what MixYun starts (`AutoplayAllow`): phones' web views play nothing a
  page starts by itself otherwise. Android's WebView serves the app's
  schemes at `https://<scheme>.localhost`, where the streams' addresses go
  there (`schemeURLOn`): the engine reads an address by its path alone.
- MyGo's `ui.TabsBase` holds Home, Roam, Library and Search. Each tab
  keeps its own history. Tapping the active tab again returns to its root.
  The tabs and mini player use separate `glass.Glass` surfaces when
  frosted glass is enabled. Search floats the search field over results.
- A finger swipes a track's row aside (#912, `trackSwipes`, MyGo's
  `mobile.SwipeRow`): to the right, Like, or Unlike for a song liked; to
  the left, Play next and Add to queue. The row closes after its action.
  While tracks are picked, rows don't swipe, as a tap picks them.
- Each text field brings the keyboard of the text it takes (#903,
  `keyboards.go`): the search box the Search key and no corrections;
  keys, tokens, IDs and paths no corrections and no capitals; addresses the
  keyboard of addresses; codes of digits the digits'; and the names the user gives a capital to start. Fields of
  free text, as tags and lyrics, keep the default keyboard.
  `TestEveryFieldHasItsKeyboard` reads the sources for a field without
  one, as no test can read what a phone's keyboard shows; Android's
  `dumpsys input_method` shows a focused field's `inputType` and
  `imeOptions` on a device.

The router doesn't show its pages as the system's stack
(`Router.SystemStack`): Material's toolbar would take a row over every
page, a tab's too, which the tabs already name. A tab's first page shows
no bar and no heading of its own (`tabBarNames`); a page reached from
another has a bar of its own, in the page's colours, with the way back
and, once a playlist's or an album's head scrolled away, the head.
Android's back gesture takes the router back. A page pulled past its
ends bounces on Android too, as on iOS (`overscroll.go`): MyGo's Android
stretch scales the whole page each frame, which took a phone's GPU 150 to
480 ms a frame where scrolling takes 3, and MyGo has no setting for it,
so `overscroll.go` sets MyGo's own variable. MyGo
keeps the window's content inside the phone's bars and cutout, and the
tabs reach under the home bar. The status bar's icons follow the theme:
light over a dark one, dark over a light one (`setBarStyle`).
`phoneshell_test.go` holds the window at 390 by 844 and 360 by 800 DIPs,
with the bars' insets, and taps it with a finger.

A phone's screen stays upright, and a tablet's turns every way (#895,
`orientation.go`): a screen whose smaller side is under 600 DIPs is a
phone's, as every iPhone and Android phone, and a foldable closed. The main
window asks MyGo's `SetOrientations` for portrait there, on Android and on
iPhones alike, as its size first shows and again as it changes, so a
foldable opened turns, and closed stays upright again. A tablet's screen is
left to the system.

The mobile app offers full-screen lyrics in windows at least 600 DIPs
wide. A window can start narrow and expand,
so the mobile shell installs the stage listeners on startup and checks
its current layout when opening the stage. Folding back to a narrow
layout closes the stage.
Android 16 may turn a large screen whatever an app asks, which
tablets need not mind: their window is laid out by its width.
`orientation_test.go` stands in for the screen and the system.

`internal/audio/output` plays on phones through `internal/phoneaudio`, a
native module of MixYun's own, in Swift and Kotlin, which only phones'
builds import ([the audio engine](audio.md)). The windows offer no choice
of output device on a phone (`onPhone` in `cmd/mixyun`), whose system
routes its audio.

The same module holds the phone's media session (#888), which
`internal/nowplaying` shows what plays in (`nowplaying_phone.go`, with
`phone.go` and its tests run on any system with a fake). The session
passes on what the controls ask, and what the audio session tells:

- **iOS**: Now Playing (`MPNowPlayingInfoCenter`), which the lock
  screen, Control Center and AirPlay show, and `MPRemoteCommandCenter`'s
  play, pause, next, previous and seek, which headphones, Bluetooth and
  CarPlay send too. The session follows interruptions and secondary audio
  hints. A system interruption must end with `.shouldResume` before the
  player can resume. Headphones unplugged pause.
- **Android**: a `MediaSession`, whose notification Android 13 and later
  show in Quick Settings, in `PlaybackService`, a service of media
  playback in the foreground while music plays (`kotlin/src/main/
  AndroidManifest.xml` declares it), with a partial wake lock, so that the
  system lets it play with the screen off. With auto-pause on it requests
  a pause on ducking and watches anonymous playback configurations. One
  active track can be MixYun's own. After a pause it waits for all tracks
  to stop, communication mode to end and audio focus to return.
  `ACTION_AUDIO_BECOMING_NOISY` pauses it. A media
  session's notification needs no `POST_NOTIFICATIONS`, which Android 13
  exempts it from, so MixYun asks for none. Its small icon is
  `res/drawable/ic_stat_mixyun.xml`, `brand/mark.svg`'s paths in white
  on transparent, which Android tints as it does every app's (#1073).

Both send interruption events separately from explicit media commands.
The shared player remembers which pause it can undo. A manual pause,
including one sent while already paused, clears that permission. Neither
platform needs microphone access for this.

The phone shows the track only as what it shows changes: it moves the
position on by itself. MixYun's own notification of each track stays
off on phones, as the media notification shows it.

VoiceOver and TalkBack (#915) read the accessibility tree MyGo gives
them, which `ui.Tester.AccessAll` reads in tests as they get it.
`TestPhoneControlsHaveNames` reads a phone's and a tablet's pages, and the
now playing sheet's: every control, and every element that takes the
focus, has a name. A page is one such element, as the router names it
with its route's title: a page named by what it shows, as an album's, an
artist's or a playlist's, takes the title its header shows, or its kind
while it loads (`titleByHead`).
A phone's music on the device (#902, `internal/app/phonemusic.go`) is one
folder, which the user doesn't choose, in place of the settings'
`MusicFolders`: Android's shared Music folder (`$EXTERNAL_STORAGE/Music`:
MyGo's `PathMusic` is the app's own there, as its HOME is the app's
files), and on iPhone and iPad MixYun's Documents (`mygo.PathDocuments`),
which the Files app shows, as `UIFileSharingEnabled` and
`LSSupportsOpeningDocumentsInPlace` in `mygo.config.ts` let it. Android
reads it only once the user allows it: `internal/phonemedia`, a native
module in Kotlin, asks for `READ_MEDIA_AUDIO` from Android 13 and
`READ_EXTERNAL_STORAGE` before, both in the manifest, through MyGo's
`PluginHost.requestPermissions`, and the module loads at its first use,
never as Go starts. Library › On this device and Settings › Playback show
Allow until then, and on iPhone and iPad Add songs, which copies what the
system's picker gives into the folder. The index scans the folder as a
computer's, and inotify watches it on Android. Tests stand in for a phone
with `Options.PhoneMusic`.

## Configuration

The `ios` and `android` sections of `mygo.config.ts` hold what phones need
from the start, so that each phone's task keeps out of that file:

- **iOS**: audio in the background (`backgroundModes`), both orientations
  on iPhones, which MixYun holds upright itself (#895), local network access with its reason and Bonjour services, as
  on a Mac, and MixYun's folder in the Files app.
- **Android**: the media playback service in the background
  (`FOREGROUND_SERVICE`, `FOREGROUND_SERVICE_MEDIA_PLAYBACK`, `WAKE_LOCK`),
  the songs on the phone (`READ_MEDIA_AUDIO`) and multicast DNS
  (`CHANGE_WIFI_MULTICAST_STATE`). MyGo declares the network and
  notifications itself.
- **Icons** (#908): Android's adaptive icon and iOS's launch screen show
  MixYun's cloud and headphones over navy. `go run ./tools/phoneicons`
  renders `brand/mark.svg` into `brand/android-foreground.png` and
  `brand/launch.png`. The Android foreground has transparent padding
  around the mark so launchers can apply their own mask.
