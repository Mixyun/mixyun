# Plugins

A plugin adds to MixYun: a page, a command, an item in the menu of every
track, a widget on the
[now playing page](getting-started.md#up-next-lyrics-and-now-playing). It
is a folder holding a manifest
and an ES module, written in TypeScript and compiled to the JavaScript
MixYun runs:

```
my-plugin/
├── plugin.json
├── index.ts    the plugin
└── index.js    what it compiles to, which MixYun runs
```

```json
{
  "id": "my-plugin",
  "name": "My Plugin",
  "version": "1.0.0",
  "author": "Your Name",
  "description": "What it does, in one sentence.",
  "main": "index.js",
  "api": 2,
  "permissions": ["playback"],
  "files": ["plugin.json", "index.js"]
}
```

`api` is the version of the plugin API the plugin is written for: 2, that
of MixYun's own interface. A plugin may also declare `apiMin` and `apiMax`,
the range of plugin API versions it runs on; without them it runs on `api`
only. MixYun refuses to install or start a plugin whose range does not
include its own plugin API, saying which version it needs or supports.
Plugins written for the web interface of MixMusic 0.4 and before need their
author to move them to the API of this page.

`permissions` declare what the plugin may do, and MixYun enforces them: a
call to an API the plugin did not ask for throws. `playback` controls the
player and its state, events and analyser; `network` reaches the internet
through `fetch`, the catalog, lyrics providers and music sources; `storage`
keeps values; `notifications` shows desktop notifications. Registering a
music source needs both `network` and `playback`. Registering a remote
favorites writer also requires `library.likes.write`. The permissions are
shown before the user enables or installs the plugin.

## The module

The module's default export is called with the API when the user enables
the plugin, and may return a function MixYun calls when it stops it: when
the user turns it off, updates or removes it, and as MixYun quits:

```ts
import type { MixYunAPI } from "./sdk"; // sdk/index.d.ts, copied beside it

export default function activate(api: MixYunAPI) {
  api.commands.register({
    id: "shout",
    title: "Shout what plays",
    shortcut: "Mod+Shift+S",
    run: () => {
      const track = api.player.state().track;
      api.ui.toast(track ? `Now: ${track.title}` : "Nothing plays");
    },
  });

  const off = api.player.on("trackchange", () => {
    const track = api.player.state().track;
    if (track) console.log("playing", track.title, "from", track.source);
  });
  return off;
}
```

Everything a plugin adds through the API (pages, sidebar items, commands,
track actions, widgets and listeners) is removed for it when it stops, and
its timers stop: return a function only for what else you started.

Make that function quick, and have it do its work at once. MixYun waits
3 seconds for it, then interrupts it; as it quits, it waits 3 seconds for
all the plugins together, then ends. What the function keeps with
`api.storage` is saved, even as MixYun quits, but nothing else it starts
that takes time finishes: the plugin has stopped, so the promises the API
gives never settle and an `await` goes no further, its requests (`fetch`,
`api.catalog`) are cancelled, and its timers never fire. To keep several
values, call `api.storage.set` for each without awaiting it.

A plugin runs in a JavaScript engine of MixYun's own, not in a browser:
the language is all there, with `async` functions, classes and the rest, as
are `console`, `setTimeout`, `setInterval`, `queueMicrotask`,
`performance.now()`, `atob`, `btoa` and `fetch`, but not the DOM, `localStorage` or
`window`. The module may import the plugin's own files, as
`import { helper } from "./helper.js"`, and nothing else. `console.log`
writes to MixYun's log, `mixyun.log` in its logs folder.

### Execution limits and recovery

Keep activation and callbacks short. MixYun gives a plugin 10 seconds per
turn of its event loop, including the microtasks that run before control
returns to the host. Waiting for a network request or a timer between turns
doesn't use this budget. Music source requests have a separate 30-second
limit, and callers can cancel them earlier. Cancelling a request doesn't
mark the plugin as failed.

Each running plugin has its own limits. Use small batches and await them
before starting more work:

- 16 outstanding network operations (including fetch and catalog requests),
  within 64 asynchronous host tasks. Slots include results awaiting delivery.
- 32 concurrent source and lyrics provider calls from the host.
- 128 active timeouts and intervals combined. Clear timers you no longer use.
- 16 MiB of UTF-8 JSON and 262,144 visited values per bridge response,
  including the root. A fetch body is limited to 10 MiB.

Excess requests reject with `RESOURCE_LIMIT`, and creating an excess timer
throws it synchronously. Oversized results fail with `RESPONSE_TOO_LARGE`.
Handle these errors by reducing concurrency or page size. The instance stays
available after these operation failures. The limits apply at the host
boundary; JavaScript allocations inside a plugin still use process memory.

A plugin can have up to 1,024 callbacks waiting in its queue. If another
callback would overflow the queue, or a turn times out, MixYun stops that
instance and removes its sources and interface entries. Other plugins keep
running. A stopped instance discards pending callbacks. Save important
state as it changes: an interrupted script may never run its cleanup.

Check the failure in **Settings → Plugins**. After fixing the problem,
reload the plugins, turn the plugin off and on, or install an updated
version. MixYun leaves a failed version stopped until a retry or update.

### From TypeScript to JavaScript

MixYun runs JavaScript, so a plugin ships what its TypeScript compiles
to: `"main"` and `"files"` name `index.js`, and `index.ts` stays with its
source, as the registry leaves it out. Any compiler that keeps the module an
ES module does; with TypeScript's own:

```sh
tsc --target ES2022 --module ESNext --moduleResolution bundler --strict index.ts
```

The plugins of this repository's `community/plugins` are written so, and
keep only their TypeScript: `bun run build:plugins` compiles them, as it
does the plugin API's own `internal/plugins/api.ts`, and the Registry
workflow publishes their JavaScript to the registry branch, where the
marketplace downloads it. A plugin of your own may be written in
JavaScript straight away too: the same module, without the types.

## The API

[sdk/index.d.ts](../sdk/index.d.ts) types the whole API; copy it next to your
plugin and import its types, as above, or in a JavaScript plugin point your
editor at it with a JSDoc `@param {import("./sdk").MixYunAPI} api`.
A track that is a podcast's episode has an `episode`, with its show, and
its artists name the show.

| object | what it gives |
|---|---|
| `api.player` | the state of the player (`state()`, with the `speed` the track plays at), the transport, the queue (`playTracks`, `playNext`, `enqueue`), events (`on("trackchange" \| "statechange" \| "progress" \| "queuechange")`) and the `analyser()` of what plays, which has the reading methods of the web's AnalyserNode: MixYun's own player, and on Windows Spotify too, in MixYun or the Spotify app on this computer, and on macOS 14.2 and later Spotify in MixYun, once macOS allowed it. While Settings › Content skips the songs YouTube labels as made with AI, the player passes over them in what plugins queue too, but the track `playTracks` starts from, and one queued by itself |
| `api.catalog` | search both services, and read albums, artists, playlists, radios and lyrics, with how far the user moved them (`offsetMs`); while Settings › Content skips the songs the user dislikes, radios leave them out |
| `api.library` | liked and disliked songs (`isLiked`, `setLiked`, `isDisliked`, `setDisliked`), and the user's mixes; while Settings › Content skips disliked songs, `api.player.next()` passes over them as Next does, and they never fire `trackchange` |
| `api.ui` | `toast`, `navigate`, `theme`, `addSidebarItem`, `addPage`, `addTrackAction`, `addWidget`, and the elements pages show |
| `api.commands` | `register` a command of the command palette, with an optional shortcut |
| `api.sources` | register a music source the main program bridges, and search one of the plugin's sources |
| `api.crypto` | generic cryptographic primitives (AES, RSA, MD5, SHA-256, random bytes) for a plugin's own request signing |
| `api.lyrics` | `registerProvider` a lyrics source the plugin provides |
| `api.settings` | the user's settings, read only; `api.settings.get().locale` is the current UI language tag (empty if unavailable) |
| `api.storage` | strings, or JSON, the plugin keeps between runs, up to 1 MB |
| `api.notify`, `api.openExternal` | a desktop notification; a web page in the browser |

### Music sources

A plugin with the `network` and `playback` permissions may register a music
source. The source supplies its own search and resolve functions; the main
program owns track IDs (`pl:<plugin>/<source>:<native>`), validates the
declared public https hosts and audio URLs, and streams the audio through its
own range opener. Nothing of the source reaches the engine directly, and
disabling the plugin unregisters it and drops prepared audio handles.

Pass one `SourceRegistration` object to `api.sources.register`. Field order
is immaterial. Omit unsupported callbacks. Group account operations under
`auth`, QR operations under `auth.qr` and personal collections under `library`.
MixYun checks types, permissions and callback dependencies before publishing
the source. Diagnostics list effective operations (for example, when both
metadata readers exist, only `metadataBatch` is used).

```js
const off = api.sources.register({
  id: "example",
  name: "Example Music",
  hosts: ["*.example.com"],
  selectQuality: true,
  async search(query) {
    // Returns tracks with source-local ids; the bridge prefixes them.
    return [{ id: "song-1", title: "Song", artists: [], durationMs: 1000, artwork: [] }];
  },
  async resolve(track, options) {
    // track.id is the canonical id the bridge gave the track; options.quality
    // is "best" or "saver" when Settings asks for data saver.
    return {
      url: "https://audio.example.com/song.mp3",
      mimeType: "audio/mpeg",
      headers: { Referer: "https://www.example.com/" },
      trackId: track.id,
      title: track.title,
      durationMs: track.durationMs,
    };
  },
  async lyrics(track) {
    // Optional: the source's own lyrics for its tracks, before the lyrics
    // sources are asked.
    return { synced: true, source: "Example Music", lines: [{ timeMs: 1000, text: "..." }] };
  },
});
```

Optional source callbacks extend what the source offers: `album(id)`,
`artist(id)`, `playlist(id)`, `radio(track)` and `suggestions(query)`. Their
tracks use source-local ids like search results, and the bridge namespaces and
validates them. `suggestions` returns tracks or `{ searches, tracks }`.
Sources without a callback simply have no entry for that capability.

Audio-source plugins can integrate with the native Accounts, Library and Roam
surfaces on hosts that expose `api.sources.nativeSlots`:

- `auth.status()` returns `{ signedIn, id?, name?, avatar?, benefit? }`, and
  `auth.signOut()` clears the plugin's session. The avatar uses a declared HTTPS
  host. When present, `auth.qr.start()` returns `{ url, key }`; the host renders
  the QR code from an HTTPS URL on a declared host (up to 134 UTF-8 bytes).
  The host polls `auth.qr.poll(key)` every two seconds until canceled, expired,
  or signed in. Poll returns `{ status, message? }` with `waiting`, `confirm`,
  `signedIn`, or `expired`. Persist the session in the plugin before reporting
  `signedIn`. The host passes the key only to that source's poll callback.
  For account-specific actions, supply a stable source-local string `id`
  (1–256 ASCII letters, digits, dots, underscores, tildes or hyphens, starting
  with a letter or digit). Preserve leading zeros. Never use a display name
  or a credential. Missing or invalid IDs leave read-only access available.
- `library.playlists()` returns personal playlist summaries and requires
  `playlist(id)` for the native detail and playback flow. `library.liked()`
  returns personal liked tracks. Use local IDs for both; if the source declares
  `auth`, signed-in accounts are shown in Library. These are read-only lists.
- `library.setLiked(nativeId, liked, expectedAccount)` is an optional host
  callback requiring `auth.status`, `library.liked` and `library.likes.write`.
  The host checks session consent and refreshes the account before dispatch.
  Check the account against the exact credentials used for the request and
  reject mismatches. Set the requested boolean state and throw on failure.
  Signing out, switching accounts or unloading the plugin invalidates consent.
  Revocation cannot undo a request already accepted by the provider.
  The local `api.library.setLiked` does not trigger this callback. This check
  applies to host dispatch; the separate `network` permission still allows
  the plugin to issue its own requests.
- `roamTags()` can offer extra labels, and `roam(tag)` provides candidates for
  both the host's built-in and contributed tags. `liked` is the special tag for
  personal favorites. Return an empty list for tags the source cannot serve.
  MixYun ranks the shared pool and applies its recommendation preferences.
  The personal mix never sends the tag `personal` or the listener's profile
  to a plugin. It picks a seed from that source's local likes and recent
  plays, falling back to a saved track from the same service. It calls
  `radio(track)` or, if absent, searches that source for the artist. Empty
  radio results are respected; failed radio calls leave likes available.
  For sources with authentication, the host checks the account before
  reading personal likes. Switching accounts invalidates in-flight results.
- `home()` can supply native Home shelves with a stable `key`, a `title`,
  and `tracks` or `playlists` using source-local IDs. Playlist summaries
  require `playlist(id)`. The host displays personal playlists from `library`
  separately on Home, so `home()` can focus on recommendations and charts.
  Use a track-only shelf with `key: "for-you"` for up to 40 personal picks.
  Omit it when the account or service has no recommendations. Each source
  has an eight-second budget, including up to 1.5 seconds for optional
  `availabilityBatch` checks. The unified Home interleaves up to 60 candidates
  and shows up to 20 ranked songs. The service filter retains the provider's
  order. Keep daily playlist cards on a separate shelf so they remain visible.
  Matching recordings share feedback. Known previews, blocked and unavailable
  tracks are excluded. Among equally accessible copies a saved version choice
  wins, followed in best-quality mode by the higher reported tier when both
  were resolved recently. The host caches tiers in memory for 30 minutes per
  account. Opening Home never asks `resolve` for an audio address.

Sources using these surfaces can use the native navigation without registering
plugin pages or sidebar items.

`fetch` responses give their `Set-Cookie` headers separately through
`response.headers.getSetCookie()`, and a request may send `Cookie` in its
headers, so a plugin can keep a session with `api.storage`.

`hosts` lists exact or `*.domain` public host names; loopback, private hosts,
credentials in URLs, non-https addresses and ports other than the default are
refused. With `selectQuality`, `resolve` gets the quality Settings asks for in
its second argument (`best` or `saver`). Choose among the streams the
current account may play. To explain the choice in Track info, return an
optional `qualityReport` alongside `url` and `mimeType`, for example
`qualityReport: { tier: "high", kbps: 320, reason: "account" }`.
Use `standard`, `high`, `lossless` or `hires` for the service's tier and
an integer bitrate in kbit/s. Report `account`, `region` or `unavailable`
only when the service confirms the corresponding limit. Omit unknown
fields. The host records the effective request with the prepared stream
and shows these details separately from the decoder's format. Changing
settings later does not relabel an existing stream.

`resolve` may declare `trackId`, `title` and
`durationMs` of the recording it found: when they disagree with the requested
track, the bridge refuses the audio as another recording rather than playing
it. A source that supplies `lyrics` answers lyrics for its own tracks before
the lyrics sources are asked; a nested `api.catalog.lyrics` call from that
callback does not re-enter plugin sources. Search results may also be read
with `await api.sources.search("example", "query")`.

#### More songs in search

`search(query, { limit, cursor })` gets the same query for each page. The
first call omits `cursor`. A source can return an array for a single page,
or an object with `tracks` and an optional `nextCursor`. For example, a
source with numeric offsets can implement the callback like this:

```js
async function search(query, { limit, cursor = "0" }) {
  const offset = Number(cursor);
  const { rows, total } = await findSongs(query, offset, Math.min(limit, 25));
  const next = offset + rows.length;
  return {
    tracks: rows.map(toTrack),
    nextCursor: rows.length && next < total ? String(next) : undefined,
  };
}
```

Advance by the service's raw rows or page number, before filtering or
merging recordings. Keep the cursor opaque, free of credentials and at most
512 UTF-8 bytes, without NUL, CR or LF. Omit it on the final page. The
host keeps it in memory for that source, query and account session. It
accepts up to 50 songs per page and 20 pages per source. Only the first
page contributes playlist summaries.

The desktop **Songs** tab lets the user request another page from one
source. Failed requests leave existing rows visible and can be retried.
An empty page, a repeated cursor or a page without new track IDs ends
pagination. Leaving the search cancels outstanding requests. Other clients
and one-shot searches still get the first page.

### Paged likes in Library

For large collections, add `library.likedPage({ limit, cursor })` alongside
`library.liked()`. The unified and per-source Library views share one load
per source. Scrolling near the end requests another page. Searching the
list, playing or shuffling the whole collection, and downloading it request
the remaining pages. Roam and other one-shot readers still call `liked()`.

Return `{ tracks, nextCursor? }` in library order, with source-local IDs.
The first call omits `cursor`; later calls pass your previous `nextCursor`.
The host requests up to 100 tracks per page and stops after 50 pages, a
repeated or missing cursor, or a page with no new valid tracks. An empty
collection returns `{ tracks: [] }`. Throw on a failed or malformed response
so the user can retry that page without losing earlier results.

Use the provider's raw offset or continuation, even when rows are filtered.
Keep cursors opaque, at most 512 UTF-8 bytes, without NUL, CR, LF or secrets.
Keep any snapshot in memory, tied to the signed-in account. Preserve it on
failed refresh and discard it on sign-out or account change. Loading another
page never writes to the local library or a remote account.

### Progressive playlist loading

Add `playlistPage(id, { limit, cursor })` alongside `playlist(id)` to show
tracks as soon as the first page is ready. The first response contains the
playlist header, the exact source-local `id`, `tracks` and an optional
`nextCursor`. Supply `trackCount` if known. Later responses only need
`tracks` and `nextCursor`. The header comes from the first response.
Standalone one-shot callers still use `playlist(id)`.

The playlist view reads the remaining pages in order, up to 50 pages of
100 tracks. Unlike likes, a playlist can intentionally repeat a track.
Advance by raw provider rows; keep the order and repeated tracks. Use the
same cursor constraints as for likes, bind each snapshot to its playlist
and account, and support multiple open playlists. Omit `nextCursor` on the
last page. A repeated cursor or an empty page with a continuation is an
error. Throw on failure: the view keeps earlier tracks and lets the user
retry the same page. A full catalog read reports the failure to its caller.

### Song comments

Register `comments(id, { limit, cursor })` to add **Song comments** to the
song menu. `id` is the track ID local to this source. The host requests
comments when the user opens the dialog or requests another page. When the
user enables **Show top comments in quiet parts** in Lyrics settings, a
source-backed lyrics view with a qualifying quiet part also requests the
first page. Return newest first, using a stable string ID for each comment
on this recording:

```ts
async function comments(id: string, { limit, cursor }: SourcePageOptions): Promise<SourceCommentPage> {
  const { rows, next } = await readPublicComments(id, limit, cursor);
  return {
    items: rows.map(row => ({
      id: row.commentId, author: row.displayName, text: row.body,
      timeMs: row.createdAtMs, likes: row.likeCount,
    })),
    nextCursor: next,
  };
}
```

Use plain text. `timeMs` (Unix milliseconds) and `likes` are optional.
Return `{ items: [] }` for an empty result. Omit `nextCursor` at the end.
The search cursor rules apply here too, scoped to this track and account.
The host accepts up to 20 comments per page and 20 pages, removes duplicate
IDs across pages and stops on a repeated cursor or a page with no new items.
It skips empty IDs or text and rows over the UTF-8 byte limits (256 for ID,
512 for author, 8192 for text). Do not send profile IDs, links or attachments.

The dialog retains previous pages in memory for back navigation. A failed
page can be retried. Closing the dialog cancels the request and drops the
pages. This callback grants no additional permissions or write actions.

### Source errors and diagnostics

A music source can throw or reject with an `Error` carrying a `code`:

```ts
throw Object.assign(new Error("Sign in again"), { code: "AUTH_EXPIRED" });
```

Choose a code from `SourceErrorCode` in the SDK. Use `AUTH_REQUIRED` for a
missing login and `AUTH_EXPIRED` for a session that needs renewal. Use
`RATE_LIMITED` when the service asks you to slow down. Omitted and unknown
codes appear as `PLUGIN_ERROR`. Keep messages safe to display. Leave out
credentials, account details and signed URLs. Codes are diagnostic hints;
they never trigger a write, an automatic retry, or a change of account.

In **Settings → Plugins**, select the information icon beside a plugin.
The snapshot shows its status, uptime, queued work and each registered
source’s capabilities, including those never used. Each source callback
used by this instance has counts of completed, failed and pending calls and
mean elapsed time including queueing, decoding and host validation. A failure shows
its category until the next successful call to that capability. Cancellation
is excluded. Calls across a plugin's sources are grouped by callback name.
A missing lyric is a normal result. Rejected responses (including invalid audio addresses,
recording mismatches and malformed pages) count once as INVALID_RESPONSE.
Results discarded after an account change do not affect health. Playing the
validated stream is a separate operation.

Refresh reads the counters locally. Copy copies the displayed snapshot,
including the plugin ID and version, without request arguments, responses,
or raw error messages. Counters reset with the instance. Retry is available
for a failed plugin and leaves other failed plugins stopped.

### Cryptography

`api.crypto` provides generic primitives for a plugin's own request signing;
no service's protocol is built in. Inputs may be strings (UTF-8) or
`ArrayBuffer`/`Uint8Array`; AES and RSA results are `Uint8Array`.

```js
const iv = api.crypto.randomBytes(16);
const cipher = api.crypto.aesEncrypt("plain text", "0123456789abcdef", iv, { mode: "cbc" });
const plain = api.crypto.aesDecrypt(cipher, "0123456789abcdef", iv, { mode: "cbc" });
const digest = api.crypto.md5("plain text"); // lowercase hex
const hash = api.crypto.sha256("plain text");
const signed = api.crypto.rsaEncryptNoPadding("data", modulusHex, exponentHex);
const pow = api.crypto.modPow("02", "010001", modulusHex);
```

AES supports 16, 24 or 32-byte keys, `cbc` (default) and `ecb` modes, and
PKCS#7 padding unless `{ padding: false }` is given. `modPow` and
`rsaEncryptNoPadding` take hexadecimal strings.

### Lyrics providers

A plugin with the `network` permission may provide a source of lyrics, by registering it under the key the
user's lyrics source order uses, as `"lrclib"` does:

```js
export default function activate(api) {
  return api.lyrics.registerProvider({
    id: "lrclib",
    name: "LRCLIB",
    async query(track, query) {
      // query: { title, artist, album, durationMs, videoId }
      const res = await fetch(`https://lrclib.net/api/get?track_name=${encodeURIComponent(query.title)}&artist_name=${encodeURIComponent(query.artist)}`);
      if (res.status === 404) return null; // no lyrics here
      const rec = await res.json();
      return { synced: true, source: "LRCLIB", lines: [{ timeMs: 1000, text: "..." }, { timeMs: 4000, text: "..." }] };
    },
  });
}
```

The provider is asked in the user's existing lyrics source order (Settings ›
Playback › Lyrics), and its lyrics may be timed line by line or word by word
like any other `Lyrics`. Built-in native sources take precedence over a
plugin of the same id; the LRCLIB source that moved to a plugin falls back to
the built-in implementation only where no plugin has taken it over. A query
returns `null` for no lyrics and throws for an unavailable source, with
`error.code` set to `"not-found"`, `"not-found-yet"` or `"not-asked"` when
it says which. The registration is removed when the plugin stops, and the
returned function removes it sooner.

### Pages and widgets

A page and a widget show elements, which their `render` function sets on
the view it gets, and sets again when they change; it may return a
function MixYun calls when the page closes, or before it renders the
page again:

```js
api.ui.addSidebarItem({ id: "home", label: "my plugin", page: "home", icon: svgString });
api.ui.addPage({
  name: "home",
  title: "my plugin",
  render(view) {
    const { text, button, row } = api.ui;
    let count = 0;
    const draw = () =>
      view.set(
        text(`Clicked ${count} times.`, { size: "subtitle" }),
        row([button("click", () => (count++, draw()), { primary: true }), button("search lofi", () => api.ui.navigate("/search?q=lofi"))]),
      );
    draw();
    return () => {}; // runs when the page closes, or refreshes
  },
});
```

The page lives at `/plugin/<plugin id>/<name>` and gets MixYun's giant
title; a widget shows on the now playing page, under the lyrics, with its
title. Refreshing the page (F5, or ⇧⌘R on macOS) renders it again, and
the widgets shown: the function `render` returned runs, then `render`,
as when the user leaves the page and comes back, but what the view
showed stays until `render` sets it anew. Elements take the theme's colours and type, as MixYun's own pages
do. `icon` is the SVG of a 24×24 icon drawn in `currentColor`.

| element | what it shows |
|---|---|
| `text(text, { tone, size })` | a paragraph; `tone` is `"muted"`, `"accent"` or `"danger"`, `size` `"small"`, `"subtitle"` or `"title"` |
| `heading(text)` | a section's title |
| `button(label, onClick, { primary })` | a button, outlined, or filled with the accent |
| `link(label, onClick or path)` | a link that does something, or shows a page |
| `tiles([...])`, `tile(title, onClick, { tone, caption })` | blocks of the theme's four tile colours, `tone` 1 to 4 |
| `row([...], { gap })`, `column([...], { gap })` | elements side by side, or one under the other |
| `toggle(label, on, onChange)` | a switch: it shows `on`, and `onChange` gets what the user chose, which shows once the plugin sets it |
| `input({ placeholder, value, onSubmit })` | a text field: `onSubmit` gets its text when the user presses Enter |
| `image(url, { size, round })` | artwork |
| `spacer(size)` | room |
| `canvas({ width, height, animate, draw })` | a drawing |

Elements are plain objects, such as `{ type: "text", text: "hi" }`, which a
plugin may write itself; `null` and `false` show nothing, and arrays are
flattened.

### Drawing

A canvas calls `draw(ctx, width, height)` to draw its frame, at every frame
while `animate` is set, unless the computer asks for less motion; `ctx` has
a part of the web's `CanvasRenderingContext2D`: `save`, `restore`,
`translate`, `rotate`, `scale`, `transform`, `setTransform`,
`resetTransform`, `beginPath`, `moveTo`, `lineTo`, `arc`, `rect`,
`quadraticCurveTo`, `bezierCurveTo`, `closePath`, `stroke`, `fill`,
`fillRect`, `strokeRect` and `clearRect`, and `fillStyle`, `strokeStyle`,
`lineWidth`, `lineCap` and `globalAlpha`. Its sizes are in points, as the
interface's, and `api.ui.theme()` gives the colours of the theme:

```js
api.ui.addWidget({
  id: "pulse",
  title: "pulse",
  render(view) {
    const levels = new Uint8Array(128);
    view.set(
      api.ui.canvas({
        height: 120,
        animate: true,
        draw(ctx, width, height) {
          api.player.analyser().getByteFrequencyData(levels);
          ctx.fillStyle = api.ui.theme().accent;
          ctx.fillRect(0, height * (1 - levels[4] / 255), width, height);
        },
      }),
    );
  },
});
```

### Tracks

Tracks have an `id` whose prefix identifies their source: `yt:` for YouTube
Music, `sp:` for Spotify, `nd:` for Navidrome, `jf:` for Jellyfin, `nas:` for
WebDAV NAS, `file:` for local files, and `pl:<plugin>/<source>:` for plugin
music sources. A track's `source` carries the corresponding source key
(`youtube`, `spotify`, `navidrome`, `jellyfin`, `nas`, `file`, or
`plugin:<plugin>/<source>`).

```js
api.ui.addTrackAction({
  id: "share",
  label: "Search the web for it",
  run: (track) => api.openExternal(`https://duckduckgo.com/?q=${encodeURIComponent(`${track.title} ${track.artists[0]?.name ?? ""}`)}`),
});
```

## Try it

1. In [Settings › Plugins](settings.md#plugins), choose **open plugins
   folder** and put your plugin's folder there, named after its `id`.
2. Choose **reload**, then enable it. A plugin that fails to start says why,
   in a notice and in the list; reload tries it again.

## Share it

Submit community plugins to
[mixyun/plugins](https://github.com/mixyun/plugins)
to publish them in MixYun's default marketplace, or see
[community/README.md](../community/README.md) for in-repo reference add-ons.
