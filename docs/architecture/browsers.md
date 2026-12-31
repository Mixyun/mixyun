# Signing in through a browser

The YouTube Music dialog (`accounts_browser.go`) lists the supported browsers
found by `internal/browser`. The user chooses a browser on the plugin card
or in Settings › Accounts. Firefox and Zen can sign in through a temporary
profile. Other browsers open a normal tab and require a separate import.
Both paths finish through `youtubeSignIn` in `internal/app`.

## Finding the browsers

`browser.Find` lists browsers alphabetically through a `system` that tests fake, so
that each system's search runs on every system:

- **Windows**: where each installer puts the program, under Program Files,
  Program Files (x86) and the user's LOCALAPPDATA, then the programs the
  registry names, under `Clients\StartMenuInternet` (for the default
  browser's choice) and `App Paths`, of the machine and of the user.
- **macOS**: the apps in /Applications and ~/Applications.
- **Linux**: the browsers' commands on PATH, then the folders their
  packages install to. A command of /snap/bin, or a script that starts
  one, as Ubuntu's `firefox` is, is a snap, whose sandbox doesn't see the
  temporary folder: its profile goes in `~/snap/<name>/common`. MixYun's
  own Flatpak sees no program of the system, and finds none.

## Temporary profiles (Firefox and Zen)

Each sign-in makes a folder `mixyun-signin-*` in the temporary folder,
readable by the user alone, and starts the browser with it, apart from the
user's own browser if it runs. The browser closes and the folder goes once
the user signed in, closed the browser, cancelled, or after 10 minutes; on
Windows, a process of the browser may hold a file a moment longer, so the
deletion tries again for a few seconds. If MixYun quits meanwhile,
`browser.KillAll` ends the browser, and the next start deletes what was
left (`RemoveLeftovers`, from `openYouTube`). On Windows, the browser's
processes are followed by their parents and the times they started, as
Windows doesn't end them with it; elsewhere it runs in a process group of
its own.

## Reading the cookies

The profile's `user.js` skips the first run's pages, and
  the offer to keep the password; `-wait-for-browser` keeps Firefox's first
  process on Windows until the browser it starts ends, and
  `MOZ_DISABLE_UPDATE_PROCESSING` keeps it from applying an update the
  user's Firefox downloaded, which would start it again apart from
  MixYun. Firefox keeps the cookies that outlast it in the profile's
  `cookies.sqlite`, whose last changes may be in its write-ahead log:
  `sqlite.go` reads it, both files, as SQLite would, in Go, and only what
  it needs: the rows of a table, in UTF-8. The cookies of containers and
  those kept for one site embedded in another are left out. WebDriver BiDi
  would read them too, but a Firefox under remote control tells the pages
  so (`navigator.webdriver`), which a sign-in page may refuse.

The sign-in is done once the cookies hold YouTube's signing cookie, and
stopped changing from one read to the next, a second apart, as the site
sets more once it comes back from Google.

## Ordinary browser tabs

For an external browser, choosing its button selects the corresponding
importer. **Open YouTube Music** resolves the browser ID again and opens
the fixed site URL in that application. MixYun does not control the tab,
monitor the profile or close the browser. Only **import** starts
`YouTubeImportCookies`. The separate import list also works for browsers
that MixYun cannot launch, including Flatpak installations.
