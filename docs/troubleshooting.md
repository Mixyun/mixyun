# Troubleshooting
<!-- docs: group=start order=90 -->

Mixyun writes what goes wrong to `mixmusic.log`, without your sign-ins:
[Settings › About](settings.md#about) › open logs folder shows it, beside
the reports of any crash, in
[the logs folder](data-and-privacy.md#the-logs-folder). Settings › About ›
report a problem opens a new issue on GitHub with your version, system,
tools, theme and plugins filled in; attach the log after reading it. After
a crash, Mixyun offers to report it the next time it starts.

![Settings › About: the version of Mixyun and whether it's the newest, with the Report a problem and Open logs folder buttons under it, and the Updates group below](shots/about.webp)

## Tracks that fail to play

When a track can't play, a toast says why, and Mixyun moves on to the
next one. Its **details** shows what Mixyun tried, in turn, and why each
try failed, with the time:

- Spotify Connect, or Spotify in Mixyun, before a Spotify track plays
  from YouTube Music;
- YouTube's player API, then yt-dlp, which find a track's stream;
- the stream itself, as many times as Mixyun tried it again;
- a download or the offline cache, or a file on this computer.

**copy** puts it all on the clipboard, as text ready for an issue, with
Mixyun's version and your system. It leaves out the names of your
accounts, cookies and tokens, your computer's addresses, and the name of
your home folder, which a path shows as `~`.

The last 10 stay until Mixyun closes, in
[Settings › About](settings.md#about) › Recent playback errors, each with
its **details**. The keyboard reaches **details** in the toast with
<kbd>Tab</kbd>, and **copy** has the focus as the details open.

## Common problems

- **A YouTube Music track doesn't play.** It says why: some are not
  available in your country, or only to signed-in adults on YouTube's own
  website. Some YouTube plays only to signed-in viewers:
  [Play audio as your account](playing-music.md#play-audio-as-your-account)
  plays those. The log says why too. The tracks Mixyun can't find the audio of itself, such as those
  made for children, [need yt-dlp](streams.md#when-yt-dlp-is-needed): check
  Settings › Storage › Tools that it is installed, and a JavaScript runtime found. Mixyun updates the yt-dlp it
  installed every day, as an old one stops finding streams; one of your
  own, chosen there, you keep up to date yourself (`yt-dlp -U`, or your
  package manager).
- **The JavaScript runtime is not found.** Opened from the Finder, the Dock
  or a desktop menu, Mixyun does not get the `PATH` of your terminal. It
  also looks where Homebrew, Deno, Bun, Volta, Scoop and WinGet install;
  elsewhere, choose the runtime in Settings › Storage › Tools.
- **YouTube Music signed you out.** Settings › Accounts says so when YouTube
  [ends the session](accounts.md#when-youtube-ends-the-session), as it does
  when you sign out of Google everywhere or change your password. Sign out
  there, then sign in again.
- **Google refuses the sign-in window** with "This browser or app may not
  be secure". Google decides this; try again later, or from another
  network. Or sign in with a browser instead, in Settings › Accounts:
  [sign in with your browser](accounts.md#sign-in-with-your-browser), with
  a profile of its own,
  [import the session](accounts.md#import-from-a-browser) of a browser you
  signed in to YouTube Music with, or
  [paste the Cookie header](accounts.md#paste-a-cookie-header) of a request
  of a signed-in music.youtube.com tab.
- **Importing a browser's session fails.** Close the browser first: while
  it runs, it may hold its cookies, or not have saved a new sign-in yet.
  Recent Chrome on Windows seals its cookies against other programs:
  import from Firefox there, or paste a cookie header. On macOS, reading
  Safari's cookies takes Full Disk Access for Mixyun, in System
  Settings › Privacy & Security. Zen and Helium are read from their
  profile folders: give the folder when Mixyun doesn't find it. On
  Linux, a browser installed from Flathub is in the list as "Chrome
  (Flatpak)", and so on, read from its folder in `~/.var/app`: Firefox,
  Chrome, Chromium, Edge and Brave.
- **Spotify plays from YouTube Music, not in Mixyun.** Spotify
  [plays in Mixyun](spotify.md#how-spotify-tracks-play) on Windows and
  macOS, with Premium, and with a sign-in made since Mixyun played
  Spotify itself: Settings › Content asks you to sign in again when yours
  is older.
- **The visualizer stays flat for Spotify on a Mac.** It hears Spotify in
  Mixyun from macOS 14.2 on, once you allowed Mixyun to record what
  other apps play, as macOS asks the first time. Allow it in System
  Settings › Privacy & Security › Screen & System Audio Recording, then
  play the track again. The log says why it can't hear.
- **Spotify refuses the sign-in.** A Spotify app in development mode serves
  only while its owner has Premium, and only the accounts added under Users
  Management in its settings, by their Spotify email. Settings › Accounts
  says which it was: see
  [Spotify](spotify.md#when-spotify-refuses-the-sign-in).
- **settings.json has a mistake.** Mixyun tells where, as "line 4,
  column 1: a comma before } has nothing after it", and goes on with the
  settings it had, without saving to the file, until you fix it. If it
  quits first, it keeps your text as `settings.json.broken` beside it, and
  saves its settings in its place. A file that doesn't read as Mixyun
  starts is kept the same way, and Mixyun starts with the settings of a
  new install: see [Settings](settings.md#when-it-has-a-mistake).
- **Mixyun takes too much memory.** Turn on Settings › About › Advanced ›
  Memory use › Record memory use, and use Mixyun as when it grew: it writes
  how it uses its memory to `memory.log` each minute, and saves a heap profile once it
  passes 1 GB, or when you press save a heap profile. Report a problem
  then tells of them: attach them to the issue. They hold only how
  Mixyun uses its memory ([the logs folder](data-and-privacy.md#the-logs-folder)).
  It's off again at the next start.
- **No tray icon on Linux.** The [tray](desktop.md#the-tray) needs
  `libayatana-appindicator3` and a desktop that shows AppIndicator icons;
  GNOME needs its AppIndicator extension. Without it, closing the window
  quits Mixyun.
- **Linux does not start it.** Install GTK 3, as
  [Getting started](getting-started.md#the-first-launch) says.
- **macOS cannot check the app,** as it is not notarized yet: open it from
  System Settings › Privacy & Security › Open Anyway, as
  [Getting started](getting-started.md#the-first-launch) says.

## Known issues

- Mixyun reads YouTube Music through the interfaces of its own website,
  and plays it through YouTube's player API and yt-dlp. When YouTube
  changes them, searching, playing or signing in can stop working until
  Mixyun or yt-dlp catches up.
- YouTube Music has no sign-in for other apps: Mixyun signs in with a
  browser session, which can do with your account what YouTube Music can.
  Treat it like a password; sign out in Settings › Accounts to delete it.
- Spotify plays in Mixyun itself only on Windows and macOS, whose
  webviews play Spotify's protected audio: WebKitGTK on Linux does not, so
  Spotify Connect plays it there.
- Spotify allows apps in development mode up to five users, while their
  owner has Premium, and lets them read less: search shows ten results of
  each kind, and the tracks of playlists you do not own stay hidden.
- Tracks YouTube restricts to some countries, to signed-in adults or to a
  channel's members do not play, as streams are found signed out while
  Play audio as your account is off. With it on, yt-dlp asks as your
  account first, at the best quality, which may play some of them.
- The macOS app is not notarized and the Windows installer is not signed
  yet, so the first launch asks you to allow it.
- The portable zip does not register
  [`mixmusic://` links](desktop.md#mixmusic-links), and Windows on Arm is
  less tested than the rest.
- The Flatpak runs in a sandbox: it sees none of your home folder except the
  profiles of browsers installed from Flathub, read-only. So a
  yt-dlp of your own must be in `~/.var/app/io.github.fzn0x.mixmusic`, a
  YouTube Music sign-in imports only from a browser that is a Flatpak too,
  and a Discord app that isn't a Flatpak shows what plays only if it was
  running when Mixyun started. Its settings and library are kept apart from
  a `.deb`, `.rpm`, AppImage or archive copy — see
  [The Flatpak](getting-started.md#the-flatpak).
