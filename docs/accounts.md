# Accounts
<!-- docs: group=start order=20 -->

Sign in to YouTube Music, Spotify, Navidrome, Jellyfin, WebDAV NAS, plugin music sources, Last.fm and ListenBrainz in MixYun, all optional:
the sign-in window, your own browser, a browser's session, brand channels, self-hosted libraries, plugin QR sign-in, scrobbling and signing out.

MixYun needs no account: YouTube Music's search, artists, albums,
playlists and radios work signed out, as soon as you open it, and local
music files play offline. Sign in for your own library and recommendations.
On an installed source's card in Marketplace › Plugins or Settings › Plugins,
choose **accounts** to manage that source in place. For YouTube Music, choose
**sign in to youtube music** when signed out. QR-based sources offer their
own sign-in button. You can also manage accounts in Settings › Accounts.

MixYun keeps each sign-in in
your system's [credential store](data-and-privacy.md#sign-ins) (the keyring
on Linux): on Windows, one the Credential Manager can't keep goes in a file
encrypted for your Windows account.

## YouTube Music

Choose **sign in to youtube music** on the plugin card or in Settings ›
Accounts. On desktop, choose one of the browsers MixYun found. If yours
is missing or you want to reuse an existing Firefox or Zen session,
choose **Import from a browser** and select it from the list.
The dialog closes after a successful sign-in. To switch channels, open
**accounts** on the same card.

![YouTube Music sign-in dialog offering Chrome, Firefox, browser import and more sign-in options](shots/accounts-youtube.webp)

### The sign-in window

Choose **More sign-in options › Sign in with Google in MixYun**. If MixYun
finds no supported browser, the Google button appears on the first screen.
MixYun opens Google's sign-in page in a new window. Sign in there as
you would in a browser. What you type
goes to Google only, so MixYun never sees your password, and it keeps
the session encrypted on your computer. The window closes once you're in.

The window needs the system's web view: WebView2 on Windows, which Windows
11 includes, and WebKitGTK 4.1 on Linux. Google sometimes refuses it with
"This browser or app may not be secure". That's Google's decision: try
again later or from another network, or use one of the ways below.

### Sign in with your browser

**Chrome, Edge, Brave, Chromium, Opera, Vivaldi, Helium and Safari:** choose
your browser, then **Open YouTube Music** if you need to sign in. This opens
a normal tab in the browser you chose. If you're already signed in, skip
that step. Close the browser, return to MixYun and choose **import**.
MixYun only reads the session when you confirm. See [Import from a
browser](#import-from-a-browser) for profile options and platform limits.

**Firefox and Zen:** choose **sign in with Firefox** or **sign in with Zen**
to start a temporary session:

1. The browser opens with a new, empty profile of its own, made for this
   sign-in alone, at YouTube Music's sign-in. Your own profiles, with
   their tabs, bookmarks and sign-ins, stay as they are: MixYun neither
   opens nor reads them.
2. Sign in to Google there.
3. Once YouTube Music is signed in, MixYun takes the session from the new
   profile, keeps YouTube's cookies alone, encrypted on your computer, as
   the window does, closes the browser and deletes the profile.

Closing the browser or choosing **cancel** ends the sign-in, as
do 10 minutes without one; the profile is deleted then too. On macOS,
Firefox and Zen go on running once you close their last window: quit them
to end it.

- **Where MixYun looks.** On Windows, where each browser installs, and
  the browsers Windows knows from the registry; on macOS, in Applications
  and the Applications folder of your home; on Linux, the browsers'
  commands, as `firefox` or `zen-browser`, and the folders their packages
  install to. Snaps work, as Ubuntu's Firefox is.
  Browsers installed from Flathub, and MixYun's own Flatpak, which sees
  none of your programs, aren't offered: use one of the ways below there.
- **How it reads the session.** Firefox and Zen keep the cookies in the
  profile's own cookie store, which MixYun reads. Nothing listens on the
  network.
- If MixYun quits during a temporary sign-in, it closes the temporary
  browser and deletes what's left of the profile at its next start.

### Import from a browser

If you're signed in to music.youtube.com in a browser, MixYun can take
that session:

1. Sign in to music.youtube.com in the browser, if you aren't.
2. **Close the browser.** While it runs, it may hold its cookies, or not
   have saved a new sign-in yet.
3. In the sign-in dialog, choose **Import from a browser** and select the
   browser. To change the default profile, choose **Use another profile**
   and enter its name or folder.
4. Choose **import**.

MixYun reads the browser's cookies with its yt-dlp, keeps YouTube's
alone, encrypted on your computer, and deletes the rest at once.

| System | Browsers |
|---|---|
| Windows | Firefox, Chrome, Chromium, Edge, Brave, Opera, Vivaldi, Helium, Zen |
| macOS | the same, and Safari |
| Linux | the same as Windows, and Firefox, Chrome, Chromium, Edge and Brave installed from Flathub |

- **Chrome on Windows.** Recent versions of Chrome on Windows seal their
  cookies against other programs, so MixYun can't read them. Import from
  Firefox there, or paste a cookie header.
- **Safari** on macOS needs Full Disk Access for MixYun, in System
  Settings › Privacy & Security, for its cookies to be read.
- **Zen and Helium** are read from their profile folders. When MixYun
  doesn't find them, choose **Use another profile** and enter its folder.
- **Flatpak browsers on Linux.** A browser installed from Flathub keeps its
  profiles in `~/.var/app`, so it shows in the list apart from the same
  browser installed otherwise, as "Chrome (Flatpak)", once its folder is
  there. MixYun's own Flatpak may read those folders, read-only, and
  imports only from them, as its sandbox sees no other folder of yours.

### Paste a cookie header

Where neither of the ways above works, paste the session yourself:

1. In a browser tab signed in to music.youtube.com, open the developer
   tools and their Network panel.
2. Reload the page, choose a request to music.youtube.com, and copy its
   **Cookie** request header. The text of a `cookies.txt` file works too.
3. In the sign-in dialog, choose **More sign-in options › Paste a cookie
   header**. Paste it and choose **Sign in**.

A cookie header is as good as your password: paste it there and nowhere
else. YouTube may end a session that goes on being used in the browser;
one copied from a private window that you then close lasts longest.

### Several Google accounts and brand channels

A session can reach more than one Google account, when you signed in to
several in the browser or the window, and an account can have brand
channels, each with its own home feed, library and likes. When yours
does, Settings › Accounts shows an **Account and channel** row (or
**Channel**, for one account with brand channels), which lists each by
name, with its handle and, for several accounts, its email. MixYun uses
the first account until you choose another there.

- A brand channel that YouTube lists without the ID MixYun needs shows in
  the list, but can't be chosen, and says so.
- If YouTube Music still answers as the account itself after you choose a
  brand channel, MixYun goes back to the one it used before, and tells
  you.

### What signing in adds

| | Signed out | Signed in |
|---|---|---|
| Home | YouTube Music's home, as it shows signed out | your own home feed and recommendations |
| Library | [MixYun's own](library.md): liked songs, mixes, podcasts, artists, downloads and history | also [Library › YouTube Music](library.md#youtube-music-playlists-albums-and-artists): your liked songs, the songs in your library, playlists, albums and artists there, in full |
| Likes and dislikes | kept in MixYun | kept in MixYun, and they reach YouTube Music |
| Albums, playlists, artists | [follow artists](library.md#artists-you-follow) in MixYun, and see their new releases | save albums and playlists, and follow artists, on YouTube Music, from their pages |
| Playlists | | make playlists on YouTube Music, add tracks of either service to them, take tracks out, and delete the ones you made |
| Podcasts | | the shows you follow are saved on YouTube Music, and episodes [start where you left them](podcasts.md#with-youtube-music) on another device |
| History | | what you play joins your YouTube Music history |

While
[Play audio as your account](playing-music.md#play-audio-as-your-account)
is off, as it is at first, tracks play the same signed in or out: your
session never goes to [yt-dlp](streams.md#when-yt-dlp-is-needed), which
finds some tracks' audio, so tracks YouTube keeps for signed-in adults,
or for a channel's members, don't play either way. With it on, yt-dlp
asks for each track as your account first, for YouTube Music Premium's
higher bitrate, at the best quality only: data saver never asks as your
account. A track it can't get that way is found signed out. When MixYun
sees your account has Premium, it offers the switch once.

### Your YouTube Music history

**Add what you play to your history**, in Settings › Accounts › YouTube
Music and on by default, adds the tracks you play to your history on
YouTube Music, which its home and its radios are made from. A track joins
it once it [played a while](library.md#history-and-recently-played), as it
does on Last.fm, not as soon as it starts. The switch also lets MixYun
tell YouTube Music how far you got in an episode, as its own player does,
so that YouTube Music on your phone
[goes on from there](podcasts.md#with-youtube-music). Turn it off to keep
what you play in MixYun.

### When YouTube ends the session

YouTube ends a session when you sign out of Google everywhere or change
your password. Settings › Accounts then says that YouTube Music refused
the sign-in: sign out there, then sign in again.

## Spotify

Spotify lets an app in development mode serve up to five accounts, and
only while the app's owner has Spotify Premium, so you sign in with a
Spotify app of your own. It takes a few minutes, once:

1. Create an app in the Spotify developer dashboard, with the Web API,
   signed in with a Spotify account that has Premium.
2. Add the redirect URI that Settings › Accounts › Spotify shows (its
   **copy** link copies it).
3. In the app's settings, under Users Management, add your name and the
   email of the Spotify account you sign in with.
4. Paste the app's **Client ID** in Settings › Accounts › Spotify, choose
   **sign in to spotify**, and finish in your browser.

![Settings › Accounts › Spotify, signed out: the four steps, with the redirect URI and its copy link, the Client ID box, "32 letters and digits", the sign in to spotify button, and a note on what Spotify's development mode allows](shots/accounts.webp)

[Spotify](spotify.md) walks through each step, says what to do when
Spotify refuses the sign-in, and explains the three ways Spotify tracks
play: in MixYun itself (Premium, on Windows and macOS), on Spotify
Connect, or from their recording on YouTube Music, which needs no Premium.

Signed in, MixYun searches Spotify beside YouTube Music, and shows your
Spotify library in
[Library › Spotify](library.md#spotify-playlists-albums-and-artists);
likes, saved albums and playlists, followed artists and followed shows
reach Spotify. [Dislikes](playing-music.md#dislikes-and-skipping) stay in
MixYun, as Spotify takes none.

## Last.fm

MixYun scrobbles what you listen to to your Last.fm profile, with a
Last.fm API account of your own:

1. Create an API account at
   [last.fm/api/account/create](https://www.last.fm/api/account/create).
   Any name and description will do, and the callback URL can stay empty.
2. Paste its **API key** and **shared secret** in Settings › Accounts ›
   Last.fm, and choose **connect to last.fm**.
3. Approve MixYun on the page that opens in your browser.

![Settings › Accounts › Last.fm, not connected: the three steps, with a link to Last.fm, the API key and Shared secret boxes, each "32 letters and digits", the connect to last.fm button, and a note that MixYun keeps them in your system's credential store](shots/accounts-lastfm.webp)

Settings › Accounts then says **Scrobbling as** your name, with a switch
that pauses scrobbling and starts it again. A track counts once half of it
played, or four minutes, and scrobbles made offline are sent once you're
back online: as soon as MixYun hears the network again, and after a send
that failed, again after 15 seconds, then twice as long each time, up to
every 5 minutes. While scrobbles wait, a line under **Scrobbling as** says
how many. When Last.fm rejects a batch of scrobbles, MixYun sends it
again in halves, so that only the one at fault is dropped. Last.fm hears
that a [live stream](playing-music.md#live-streams) plays, but it isn't
scrobbled, and [podcasts' episodes](podcasts.md#not-counted) aren't either.

**Send likes as loves**, off at first, sends each song you like to Last.fm
as a love, and each you unlike as the love taken back.

When Last.fm no longer accepts the connection, Settings › Accounts says so.
Plays you hear meanwhile still count and wait with the earlier ones. Choose
**connect again** and approve MixYun in your browser: the connection
returns with the API key and secret kept, and every waiting scrobble is
sent. If you approve as another Last.fm user, MixYun asks whether to send
the waiting scrobbles to that profile or drop them. **Disconnect** forgets
the connection and drops the scrobbles not sent yet, and its question says
how many.

## ListenBrainz

MixYun scrobbles to [ListenBrainz](https://listenbrainz.org) too, beside
Last.fm or without it, with the user token of your free account, or to a
server of your own that speaks its API:

1. Copy your **user token** from
   [listenbrainz.org/settings](https://listenbrainz.org/settings/), or
   from your own server's settings.
2. Paste it in Settings › Accounts › ListenBrainz, and choose **connect to
   listenbrainz**.

MixYun checks the token with the server, and shows **Scrobbling as** the
name the server knows you by. A token the server refuses, or on
ListenBrainz itself one that isn't one of its tokens of 36 characters,
says "ListenBrainz doesn't accept this token", and nothing is kept. A good
one goes in your system's credential store, as Last.fm's connection does,
until you disconnect.

**Server** stays empty for ListenBrainz itself
(`https://api.listenbrainz.org`). A ListenBrainz of your own takes its
address, and [Maloja](https://github.com/krateng/maloja) its address
followed by `/apis/listenbrainz`. A server's address must be `https://`,
but on your local network: there, plain `http://` works too, and
MixYun warns that the token travels to it unencrypted, for anyone on the
network to read.

What counts is what counts on Last.fm: a track over 30 seconds, once half
of it or 4 minutes played, without the parts
[SponsorBlock skips](playing-music.md#skipping-parts-of-videos).
Episodes, files that name no artist and live streams are left out. When a
track starts, ListenBrainz hears that it plays; once it counts, it gets
the listen, with its title, first artist and album, how long it is, that
MixYun sent and played it, and for YouTube Music and Spotify tracks the
service and the track's page there, with Spotify's address and the
recording's ISRC where they're known. Listens that wait, offline or while
the server doesn't answer, are kept, and go as Last.fm's do: up to 1,000
at a time, one request a second at most, as ListenBrainz asks, and after
the wait it asks for when it has had too many. A line under **Scrobbling
as** says how many wait.

When the server no longer accepts the token, as after you made a new one,
Settings › Accounts asks for a new token. Plays you hear meanwhile still
count and wait with the others; a new token sends them all. If the new
token is another user's, MixYun asks whether to send the waiting listens
to that account or drop them. **Disconnect** forgets the token and drops
the listens not sent yet, and its question says how many.

**Send likes as loves**, off at first, sends each song you like to
ListenBrainz as a love, and each you unlike as the love taken back, on the
recording its play was heard as. A song that didn't play since you
connected is looked for in ListenBrainz's metadata, and left out when
nothing matches.

If you also linked Spotify to your account on ListenBrainz's site, it
hears your Spotify plays from Spotify as well: they count twice. Turn one
of the two off.

## Navidrome (Subsonic)

Connect a personal Navidrome or Subsonic-compatible server in Settings › Accounts by entering your server URL, username, and password. MixYun authenticates with Subsonic API v1.16.1 salted MD5 tokens (never sending your raw password on each request) and streams tracks in their original untranscoded format (`format=raw`).

## Jellyfin

Connect a read-only Jellyfin server in Settings › Accounts with your server URL and an access token:

- **User access token:** resolves your Jellyfin user identity (`GET /Users/Me`) and unlocks music library browsing, search, range-based original-file playback, and **read-only user playlists** scoped to the selected music library.
- **Dashboard API key:** allows music library search and playback without a user identity; playlist views prompt for a user access token.

After connecting, choose which Jellyfin music library to use. MixYun pins the server ID and library ID so items from other servers or libraries are never mixed in, and sends tokens exclusively in the `X-Emby-Token` header without following cross-origin redirects.

## WebDAV NAS

Connect a WebDAV music folder (such as fnOS / 飞牛 NAS) in Settings › Accounts. HTTPS works on any host; plain HTTP is allowed only on private LAN IP addresses. For self-signed LAN HTTPS certificates, MixYun displays the certificate's leaf SHA-256 fingerprint and lets you pin it explicitly. See [Music on this computer](local-music.md) for scanning and sidecar `.lrc` lyrics over WebDAV.

## Plugin music sources

Enabled music-source plugins installed from the [Marketplace](marketplace.md) that declare `auth` support appear natively under Settings › Accounts — displaying your signed-in account name, avatar, and Sign out button, or a **QR sign-in** button when the plugin supports QR authentication. Their marketplace card offers the same QR sign-in directly, and installs the plugin as part of signing in when needed. Once signed in, the plugin's playlists, liked songs, Home shelves, and Roam candidates appear across MixYun's native pages.

## Signing out

Each account has its button in Settings › Accounts, which asks first:

- **YouTube Music: sign out.** MixYun forgets your session; your library stays on YouTube Music.
- **Spotify: sign out.** MixYun forgets your Spotify sign-in.
- **Navidrome / Jellyfin / WebDAV NAS: disconnect.** MixYun removes the stored server credentials and cached session metadata.
- **Plugin music sources: sign out.** Calls the plugin's `auth.signOut()` and invalidates any held audio stream tokens.
- **Last.fm: disconnect.** MixYun forgets the connection; your scrobbles stay on Last.fm.
- **ListenBrainz: disconnect.** MixYun forgets the token; your listens stay on ListenBrainz, or on your server.

Signing out deletes the sign-in from your computer. What MixYun keeps
itself, your [liked songs, mixes and history](library.md), stays. The YouTube Music
session is a browser session, which can do with your account what YouTube
Music can: treat it like a password, and sign out to delete it.
