// Types of the MixMusic plugin API, version 2, for plugin authors: that of
// MixMusic's own interface, which a plugin declares with "api": 2 in its
// plugin.json.
//
// A plugin's module exports a default function that MixMusic calls with the
// API when the user enables the plugin. It may return a function, which
// MixMusic calls when the plugin is disabled, updated or removed, and as
// MixMusic quits:
//
//   import type { MixMusicAPI } from "./sdk";
//
//   export default function activate(api: MixMusicAPI) {
//     const off = api.player.on("trackchange", () => console.log(api.player.state().track?.title));
//     return off;
//   }
//
// MixMusic runs the JavaScript a plugin's TypeScript compiles to.
// Everything a plugin adds through the API (sidebar items, pages, track
// actions, widgets, commands and listeners) is removed for it when it
// stops, and its timers stop. Keep each synchronous turn under 10 seconds.
// An interrupted plugin may skip cleanup. See docs/plugins.md for limits
// and recovery.

/** A service tracks come from; "local" is a mix made in MixMusic. Plugin sources use "plugin:<plugin id>/<source id>". */
export type Source =
  | "youtube"
  | "spotify"
  | "local"
  | "navidrome"
  | "jellyfin"
  | "nas"
  | "file"
  | `plugin:${string}`;

export interface Image {
  url: string;
  width?: number;
  height?: number;
}

/** A link to an artist or an album; id is set when the service has a page for it. */
export interface Ref {
  id?: string;
  name: string;
}

/** Optional source-reported stream details, separate from decoder measurements. */
export interface QualityReport {
  tier?: "standard" | "high" | "lossless" | "hires";
  /** Nominal bitrate in kbit/s, as a positive integer. */
  kbps?: number;
  /** Include only when the service explicitly reports this limitation. */
  reason?: "account" | "unavailable" | "region";
}

/** Optional recording attributes. Preserve style labels separately from general tags. */
export interface TrackMetadata {
  genre?: string;
  genres?: string[];
  language?: string;
  releaseYear?: number;
  tags?: string[];
  /** Song moods only. Omit activities, playlists and other general tags. */
  moods?: ("calm" | "relaxed" | "comforting" | "romantic" | "sweet" | "upbeat" |
    "energetic" | "sad" | "nostalgic" | "longing" | "lonely" | "moving")[];
  isrc?: string;
}

/** A track. Its id starts with its service: "yt:" for YouTube Music, "sp:" for Spotify. */
export interface Track extends TrackMetadata {
  id: string;
  source: Source;
  title: string;
  artists: Ref[];
  album?: Ref | null;
  durationMs: number;
  artwork: Image[];
  explicit?: boolean;
  video?: boolean;
  url?: string;
  /** Set for a podcast's episode; its artists then name its show. */
  episode?: Episode;
}

/** What a podcast's episode has besides a track's. */
export interface Episode {
  /** The show; id is set when the service has a page for it. */
  show: Ref;
  /** The day it came out, as 2026-10-30, or its month or year alone. */
  released?: string;
  /** Where the user left it on its service, signed in, and whether they heard it all. */
  resumeMs?: number;
  played?: boolean;
}

export interface Album {
  id: string;
  source: Source;
  title: string;
  artists: Ref[];
  kind?: "album" | "single" | "ep";
  year?: string;
  artwork: Image[];
  trackCount?: number;
  tracks: Track[];
  url?: string;
}

export interface Artist {
  id: string;
  source: Source;
  name: string;
  artwork: Image[];
  subtitle?: string;
  description?: string;
  topTracks: Track[];
  albums: Album[];
  singles: Album[];
  related: Ref[];
  url?: string;
  /** The ID of the playlist of all the artist's songs, where their service has one, as YouTube Music does: `catalog.playlist` reads it. */
  songsId?: string;
}

export interface Playlist {
  id: string;
  source: Source;
  title: string;
  description?: string;
  owner?: string;
  artwork: Image[];
  trackCount?: number;
  tracks: Track[];
  editable?: boolean;
  url?: string;
  saved?: boolean;
  deletable?: boolean;
  /** Set for a playlist the user made on its service, not one they saved or collaborate on. */
  mine?: boolean;
  /** Set for a playlist others than its owner add to. */
  collaborative?: boolean;
  /** Who may open the playlist, where its service tells. */
  privacy?: "public" | "unlisted" | "private";
}

export interface SearchResults {
  tracks: Track[];
  /** Videos of YouTube that aren't songs, as DJ sets and live recordings; YouTube Music's only. */
  videos: Track[];
  albums: Album[];
  artists: Artist[];
  playlists: Playlist[];
}

export interface SearchResponse {
  youtube: SearchResults;
  spotify: SearchResults;
  spotifySignedIn: boolean;
  errors: string[];
}

export interface Lyrics {
  synced: boolean;
  instrumental?: boolean;
  /**
   * Lines of the lyrics; timeMs is when a line is sung, when synced. Lines
   * synced word by word have their words too, each sung from startMs to
   * endMs, in the order they come in text.
   */
  lines: {
    timeMs: number;
    text: string;
    words?: { text: string; startMs: number; endMs: number }[];
  }[];
  source: string;
  /**
   * The address of the source, for sources whose licence asks apps that
   * show their lyrics to credit them with it, as Unison's does: its page
   * of the song.
   */
  sourceUrl?: string;
  /**
   * Who gave the lyrics to their source, for sources that ask apps to
   * credit them too, as Unison does. A plugin that shows Unison's lyrics
   * credits both, linked: "Lyrics from Unison · submitted by <by>", with
   * Unison linked to sourceUrl and the name to byUrl.
   */
  by?: string;
  /** The address of by's page on the source, when it has one. */
  byUrl?: string;
  /** The language of the lyrics, as "ja", when known. */
  language?: string;
  /**
   * Why the lyrics don't show as their source has them, as synced lyrics
   * of a song shown without their times with a longer music video of it.
   */
  note?: string;
  /**
   * How far the lyrics show moved, in milliseconds: earlier above 0, as an
   * LRC [offset:] tag moves them, later below. It is the timing the user
   * gave this song's lyrics, above them, and Settings' Lyrics timing of
   * every song, added. The line sung is the last whose timeMs is at most
   * positionMs + offsetMs; at another speed, Settings' part grows with it.
   */
  offsetMs: number;
}

export interface PlayerSnapshot {
  track: Track | null;
  playing: boolean;
  positionMs: number;
  durationMs: number;
  /** From 0 to 1. */
  volume: number;
  shuffle: boolean;
  repeat: "off" | "all" | "one";
  queue: Track[];
  /** The position of the current track in the queue, or -1. */
  index: number;
  /** The speed the current track plays at, at its own pitch: 1 is its own speed, 1.25 a quarter faster. positionMs and durationMs are the track's own time, which moves on at this speed. Tracks Spotify plays, and live streams, are always at 1. */
  speed: number;
}

/** What plugins may hear of the player. */
export type PlayerEvent = "trackchange" | "statechange" | "progress" | "queuechange";

/** Plugins' render functions may return a cleanup function. */
export type Cleanup = void | (() => void);

/** What pages and widgets show: elements, which api.ui's functions make, or plain objects of their shape. null, undefined and false show nothing, and arrays are flattened. */
export type Element =
  | { type: "text"; text: string; tone?: "muted" | "accent" | "danger"; size?: "small" | "body" | "subtitle" | "title" }
  | { type: "heading"; text: string }
  | { type: "button"; label: string; onClick?: () => void; primary?: boolean }
  | { type: "link"; label: string; onClick?: () => void; path?: string }
  | { type: "tiles"; children: Children }
  | { type: "tile"; title: string; onClick?: () => void; tone?: number; caption?: string }
  | { type: "row" | "column"; children: Children; gap?: number }
  | { type: "toggle"; label: string; on: boolean; onChange?: (on: boolean) => void }
  | { type: "input"; placeholder?: string; value?: string; onSubmit?: (text: string) => void }
  | { type: "image"; url: string; size?: number; round?: boolean }
  | { type: "spacer"; size: number }
  | { type: "canvas"; width?: number; height?: number; animate?: boolean; draw(ctx: Context2D, width: number, height: number): void };

export type Children = Element | string | null | undefined | false | Children[];

/** The view a page or a widget renders into: set replaces what it shows. */
export interface View {
  set(...elements: Children[]): void;
  clear(): void;
}

/** The part of the web's CanvasRenderingContext2D a canvas draws with; sizes are in the interface's units, as CSS pixels. */
export interface Context2D {
  readonly canvas: { readonly width: number; readonly height: number };
  fillStyle: string;
  strokeStyle: string;
  lineWidth: number;
  lineCap: string;
  globalAlpha: number;
  save(): void;
  restore(): void;
  translate(x: number, y: number): void;
  rotate(angle: number): void;
  scale(x: number, y: number): void;
  transform(a: number, b: number, c: number, d: number, e: number, f: number): void;
  setTransform(a: number, b: number, c: number, d: number, e: number, f: number): void;
  resetTransform(): void;
  beginPath(): void;
  moveTo(x: number, y: number): void;
  lineTo(x: number, y: number): void;
  arc(x: number, y: number, radius: number, startAngle: number, endAngle: number, counterclockwise?: boolean): void;
  rect(x: number, y: number, width: number, height: number): void;
  quadraticCurveTo(cpx: number, cpy: number, x: number, y: number): void;
  bezierCurveTo(cp1x: number, cp1y: number, cp2x: number, cp2y: number, x: number, y: number): void;
  closePath(): void;
  stroke(): void;
  fill(): void;
  fillRect(x: number, y: number, width: number, height: number): void;
  strokeRect(x: number, y: number, width: number, height: number): void;
  /** Clearing the whole canvas drops what was drawn before; every frame starts clear. */
  clearRect(x: number, y: number, width: number, height: number): void;
}

/** The reading methods and properties of the web's AnalyserNode, of what MixMusic's own player plays. */
export interface Analyser {
  readonly fftSize: number;
  readonly frequencyBinCount: number;
  readonly minDecibels: number;
  readonly maxDecibels: number;
  readonly smoothingTimeConstant: number;
  getByteFrequencyData(array: Uint8Array): void;
  getFloatFrequencyData(array: Float32Array): void;
  getByteTimeDomainData(array: Uint8Array): void;
  getFloatTimeDomainData(array: Float32Array): void;
}

/** The colours of the theme, as CSS hex. */
export interface Theme {
  accent: string;
  accentText: string;
  text: string;
  muted: string;
  background: string;
  surface: string;
  tiles: [string, string, string, string];
  tileText: string;
  dark: boolean;
}

/** Optional Error.code for a thrown or rejected music source operation.
 * Unknown codes are shown as PLUGIN_ERROR. Never include secrets in messages.
 * See Source errors and diagnostics in docs/plugins.md. */
export type SourceErrorCode =
  | "AUTH_REQUIRED" | "AUTH_EXPIRED" | "NETWORK_ERROR" | "TIMEOUT"
  | "RATE_LIMITED" | "NOT_FOUND" | "UNAVAILABLE" | "PERMISSION_DENIED"
  | "UNSUPPORTED" | "INVALID_RESPONSE" | "PLUGIN_ERROR"
  | "RESOURCE_LIMIT" | "RESPONSE_TOO_LARGE";

/** Each continuation requests another page from the same source. */
export interface SourcePageOptions {
  limit: number;
  /** Absent on the first page. Pass opaque cursors through unchanged. */
  cursor?: string;
}
export type SourceSearchOptions = SourcePageOptions;

/** Read-only, plain-text comments for a single recording. */
export interface SourceCommentPage {
  items: {
    /** Stable within this recording. Use a string to preserve large IDs. */
    id: string;
    author: string;
    text: string;
    /** Unix milliseconds. */
    timeMs?: number;
    likes?: number;
  }[];
  nextCursor?: string;
}

/** A page of personal likes. Return source-local IDs in library order. */
export interface SourceLikedPage {
  tracks: Track[];
  nextCursor?: string;
}

/** First page: include the playlist header and local id. Later pages only need tracks. */
export type SourcePlaylistPage = Partial<Playlist> & { tracks: Track[]; nextCursor?: string };

export type SourceSearchResult = Track[] | {
  tracks: Track[];
  playlists?: Playlist[];
  /** Omit at the end. At most 512 UTF-8 bytes. Never include credentials. */
  nextCursor?: string;
};

/** The current account's access to one recording. `playable` means full
 * access is confirmed but its billing category is not disclosed. */
export interface SourceAvailability {
  id: string;
  state: "free" | "vip" | "purchased" | "playable" | "preview" | "restricted" | "unavailable" | "unknown";
}

export interface SourceAccount {
  signedIn: boolean;
  /** Stable, opaque account ID scoped to this source. Never a credential or
   * display name. Omit if unavailable. Use 1–256 ASCII letters, digits or
   * . _ ~ - starting with a letter or digit. Preserve leading zeros. */
  id?: string;
  name?: string;
  avatar?: string;
  benefit?: string;
}

/** Supply a URL or a base64-encoded, opaque black-and-white square PNG
 * (21–132 pixels per side, at most 32 KiB decoded) issued by the provider. */
export type SourceQRChallenge = { key: string } & (
  | { url: string; png?: never }
  | { png: string; url?: never }
);

export interface SourceQRResult {
  status: "waiting" | "confirm" | "signedIn" | "expired";
  message?: string;
}

export interface SourceHomeShelf {
  /** Stable shelf key for Home arrangements. Use "for-you" for a track-only
   * recommendation shelf (up to 40 tracks) to join the unified Home mix.
   * Keep charts, playlists and other shelves under their own keys. */
  key: string;
  title: string;
  tracks?: Track[];
  /** Requires playlist(id). */
  playlists?: Playlist[];
}

export interface MixMusicAPI {
  /** MixMusic's version. */
  readonly version: string;
  /** The plugin's own id. */
  readonly plugin: string;

  player: {
    state(): PlayerSnapshot;
    play(): Promise<void>;
    pause(): Promise<void>;
    toggle(): Promise<void>;
    /** Skips to the next track, as Next does: past the songs the user dislikes, while Settings › Playback skips them. */
    next(): Promise<void>;
    previous(): Promise<void>;
    seek(positionMs: number): Promise<void>;
    /** From 0 to 1. */
    setVolume(volume: number): void;
    /** Replaces the queue with tracks and plays the one at start. */
    playTracks(tracks: Track[], start?: number): Promise<void>;
    /** Puts tracks right after the current one. */
    playNext(tracks: Track[]): void;
    /** Adds tracks at the end of the queue. */
    enqueue(tracks: Track[]): void;
    /** Listens to the player; returns the function that stops listening. */
    on(event: PlayerEvent, listener: () => void): () => void;
    /** The analyser of MixMusic's own player, of fftSize 256: silence while it plays nothing. Spotify's audio, played on a Spotify Connect device, does not reach it. */
    analyser(): Analyser;
  };

  /**
   * Music sources this plugin registers: the main program bridges search and
   * playback, validates hosts and audio, namespaces track IDs, and removes
   * the source when this plugin stops. register() requires the plugin's
   * "network" and "playback" permissions.
   */
  sources: {
    /**
     * Implement an existing media namespace. The package and source IDs must
     * match, with sources.provider permission and no network permission.
     * The host handles credentials and I/O. search, home and browse return
     * request plans. results and library map service pages to media objects.
     * resolve receives recording metadata and returns a playback route.
     * Returns the function that unregisters this provider.
     */
    registerProvider(
      id: string,
      handle: (method: "search" | "home" | "browse" | "results" | "library" | "resolve", input: unknown) => unknown,
    ): () => void;
    /** Present on API v2 hosts with native account, library and roam slots. */
    readonly nativeSlots?: true;
    /** Search can return playlist summaries opened through playlist(id). */
    readonly searchPlaylists?: true;
    /**
     * Registers a source. Returned tracks have source-local ids (the bridge
     * prefixes them as "pl:<plugin>/<source>:<id>"), and resolve receives
     * the canonical track. hosts is the allowlist of public https host names
     * (exact or *.domain) the source may return audio, artwork and track links
     * on.
     *
     * With selectQuality, resolve gets the quality Settings asks for in its
     * second argument. resolve may declare trackId, title and durationMs of
     * the audio it found; when they disagree with the requested track the
     * bridge refuses it as another recording. With lyrics, the source
     * answers lyrics for its own tracks before the lyrics sources.
     * Returns the function that unregisters it.
     */
    register(source: {
      id: string;
      name: string;
      hosts: string[];
      selectQuality?: boolean;
      search(query: string, options?: SourceSearchOptions): SourceSearchResult | Promise<SourceSearchResult>;
      resolve(track: Track, options?: { quality: "best" | "saver" }): {
        qualityReport?: QualityReport;
        url: string;
        mimeType: string;
        /** Optional audio stream headers; only Referer, User-Agent and Origin are accepted. */
        headers?: Record<string, string>;
        trackId?: string;
        title?: string;
        durationMs?: number;
      } | Promise<{
        qualityReport?: QualityReport;
        url: string;
        mimeType: string;
        /** Optional audio stream headers; only Referer, User-Agent and Origin are accepted. */
        headers?: Record<string, string>;
        trackId?: string;
        title?: string;
        durationMs?: number;
      }>;
      lyrics?(track: Track): Lyrics | null | Promise<Lyrics | null>;
      /** Read newest comments by source-local track ID. No profile or media URLs. */
      comments?(id: string, options: SourcePageOptions): SourceCommentPage | Promise<SourceCommentPage>;
      /** Optional: open an album of this source. Tracks use source-local ids. */
      album?(id: string): Album | Promise<Album>;
      /** Optional: open an artist of this source. Tracks use source-local ids. */
      artist?(id: string): Artist | Promise<Artist>;
      /** Optional: open a playlist of this source. Tracks use source-local ids. */
      playlist?(id: string): Playlist | Promise<Playlist>;
      /** Optional progressive reader. Requires playlist(). Preserve repeats and playlist order. */
      playlistPage?(id: string, options: SourcePageOptions): SourcePlaylistPage | Promise<SourcePlaylistPage>;
      /** Optional: tracks like the one given, from this source. */
      radio?(track: Track): Track[] | { tracks: Track[] } | Promise<Track[] | { tracks: Track[] }>;
      /** Optional: what this source suggests for the typed query. */
      suggestions?(query: string): Track[] | { searches?: string[]; tracks?: Track[] } | Promise<Track[] | { searches?: string[]; tracks?: Track[] }>;
      /** Optional: the host renders this account in Settings › Accounts. */
      auth?: {
        status(): SourceAccount | Promise<SourceAccount>;
        signOut(): void | Promise<void>;
        qr?: {
          start(): SourceQRChallenge | Promise<SourceQRChallenge>;
          poll(key: string): SourceQRResult | Promise<SourceQRResult>;
        };
      };
      /** Optional: personal collections in the host's Library. */
      library?: {
        /** Requires playlist(id). Summaries use the same source-local IDs. */
        playlists?(): Playlist[] | Promise<Playlist[]>;
        liked?(): Track[] | Promise<Track[]>;
        /** On-demand Library reader (100 tracks per page, up to 50 pages). Requires liked() for one-shot callers. */
        likedPage?(options: SourcePageOptions): SourceLikedPage | Promise<SourceLikedPage>;
        /** Host-only request after explicit account consent. Requires the
         * library.likes.write permission, auth.status with a stable id and
         * library.liked. Check expectedAccount against the credentials used
         * for this request. Set the desired state; never toggle. Reject on error. */
        setLiked?(nativeId: string, liked: boolean, expectedAccount: string): void | Promise<void>;
      };
      /** Optional recording details. Only IDs native to this source are sent. */
      metadata?(id: string): TrackMetadata | Promise<TrackMetadata>;
      /** Up to 60 source-local IDs. Omit uncertain results. Never return stream URLs. */
      availabilityBatch?(ids: string[]): SourceAvailability[] | Promise<SourceAvailability[]>;
      /** Preferred over metadata. Up to five IDs. Omit missing rows, order is arbitrary. */
      metadataBatch?(ids: string[]): (TrackMetadata & { id: string })[] | Promise<(TrackMetadata & { id: string })[]>;
      /** Optional: additional labels for the host's Roam page. Requires roam. */
      roamTags?(): string[] | Promise<string[]>;
      /** Optional: candidates for a tag. Unknown tags may return an empty list. */
      roam?(tag: string): Track[] | { tracks: Track[] } | Promise<Track[] | { tracks: Track[] }>;
      /** Optional: recommendations or charts for the host's Home, with source-local IDs. */
      home?(): SourceHomeShelf[] | Promise<SourceHomeShelf[]>;
    }): () => void;
    /** Searches one of this plugin's registered sources through the bridge. */
    search(id: string, query: string): Promise<Track[]>;
  };

  catalog: {
    /** Searches YouTube Music, and Spotify when the user signed in. */
    search(query: string): Promise<SearchResponse>;
    album(id: string): Promise<Album>;
    artist(id: string): Promise<Artist>;
    playlist(id: string): Promise<Playlist>;
    /** Tracks like the one given. While Settings › Playback skips the songs the user dislikes, it leaves them out. */
    radio(track: Track): Promise<Track[]>;
    lyrics(track: Track): Promise<Lyrics>;
  };

  library: {
    isLiked(trackId: string): boolean;
    /** Liking a disliked track takes the dislike back. */
    setLiked(track: Track, liked: boolean): Promise<void>;
    isDisliked(trackId: string): boolean;
    /** Dislikes a track, or takes the dislike back: a track is liked or disliked, not both. MixMusic keeps the dislike, and sends a YouTube Music track's there when the user signed in. While Settings › Playback skips the songs the user dislikes, the queue passes over the track, and moves on from it at once when it plays. */
    setDisliked(track: Track, disliked: boolean): Promise<void>;
    /** The playlists made in MixMusic. */
    mixes(): Playlist[];
    createMix(title: string, tracks?: Track[]): Promise<Playlist>;
  };

  ui: {
    toast(message: string, options?: { tone?: "info" | "error" | "success" }): void;
    /** Shows a page of the app, as "/search?q=jazz" or "/plugin/<id>/<page>". */
    navigate(path: string): void;
    /** Adds an item to the sidebar, opening one of the plugin's pages. icon is an SVG string of a 24×24 icon drawn in currentColor. */
    addSidebarItem(item: { id: string; label: string; icon?: string; page: string }): () => void;
    /** Adds a page at /plugin/<plugin id>/<name>, rendered into a container. */
    addPage(page: { name: string; title: string; render(view: View): Cleanup }): () => void;
    /** Adds an item to the menu of every track. */
    addTrackAction(action: { id: string; label: string; run(track: Track): void }): () => void;
    /** Adds a section to the now playing page. */
    addWidget(widget: { id: string; title: string; render(view: View): Cleanup }): () => void;
    /** The colours of the theme, which pages and canvases draw in. */
    theme(): Theme;
    text(text: string, options?: { tone?: "muted" | "accent" | "danger"; size?: "small" | "body" | "subtitle" | "title" }): Element;
    heading(text: string): Element;
    button(label: string, onClick: () => void, options?: { primary?: boolean }): Element;
    /** A link that does something, or shows a page of the app, as "/search?q=jazz". */
    link(label: string, target: (() => void) | string): Element;
    tiles(tiles: Children): Element;
    tile(title: string, onClick: () => void, options?: { tone?: number; caption?: string }): Element;
    row(children: Children, options?: { gap?: number }): Element;
    column(children: Children, options?: { gap?: number }): Element;
    /** A switch, which shows on: onChange gets what the user chose, which shows once the view is set again. */
    toggle(label: string, on: boolean, onChange: (on: boolean) => void): Element;
    input(options: { placeholder?: string; value?: string; onSubmit(text: string): void }): Element;
    image(url: string, options?: { size?: number; round?: boolean }): Element;
    spacer(size: number): Element;
    /** A drawing, which draw makes, at every frame while animate is set, unless the computer asks for less motion. */
    canvas(options: { width?: number; height?: number; animate?: boolean; draw(ctx: Context2D, width: number, height: number): void }): Element;
  };

  commands: {
    /** Adds a command to the command palette, with an optional shortcut as "Mod+Shift+P" (Mod is Ctrl, or Cmd on macOS). */
    register(command: { id: string; title: string; shortcut?: string; run(): void }): () => void;
  };

  lyrics: {
    /** Registers a lyrics provider; returns the function that unregisters it. It is unregistered when the plugin stops. */
    registerProvider(provider: LyricsProvider): () => void;
  };

  settings: {
    /** The user's settings, read only. */
    get(): Readonly<Record<string, unknown>>;
  };

  /** Values the plugin keeps between runs, up to 1 MB. */
  storage: {
    get(key: string): Promise<string | undefined>;
    set(key: string, value: string): Promise<void>;
    delete(key: string): Promise<void>;
    getJSON<T>(key: string, fallback: T): Promise<T>;
    setJSON(key: string, value: unknown): Promise<void>;
  };

  /** Shows a desktop notification. */
  notify(title: string, body: string): Promise<void>;
  /** Opens a web page in the default browser. */
  openExternal(url: string): Promise<void>;
  /** Generic cryptographic primitives for request signing: no service's protocol lives here. Strings are UTF-8; binary inputs are ArrayBuffer or Uint8Array. */
  crypto: {
    /** MD5 of data as lowercase hex. */
    md5(data: string | ArrayBuffer | Uint8Array): string;
    /** SHA-256 of data as lowercase hex. */
    sha256(data: string | ArrayBuffer | Uint8Array): string;
    /** n cryptographically random bytes. */
    randomBytes(n: number): Uint8Array;
    /** AES encryption with PKCS#7 padding unless disabled; mode "cbc" (default) or "ecb". */
    aesEncrypt(
      data: string | ArrayBuffer | Uint8Array,
      key: string | ArrayBuffer | Uint8Array,
      iv?: string | ArrayBuffer | Uint8Array | null,
      options?: { mode?: "cbc" | "ecb"; padding?: boolean },
    ): Uint8Array;
    /** AES decryption, the inverse of aesEncrypt. */
    aesDecrypt(
      data: string | ArrayBuffer | Uint8Array,
      key: string | ArrayBuffer | Uint8Array,
      iv?: string | ArrayBuffer | Uint8Array | null,
      options?: { mode?: "cbc" | "ecb"; padding?: boolean },
    ): Uint8Array;
    /** base^exponent mod modulus, all hexadecimal strings; result as lowercase hex. */
    modPow(base: string, exponent: string, modulus: string): string;
    /** Raw RSA (no padding) of big-endian data; modulus and exponent are hexadecimal strings. */
    rsaEncryptNoPadding(data: string | ArrayBuffer | Uint8Array, modulus: string, exponent: string): Uint8Array;
  };
}

/** The track query a lyrics provider is asked with. */
export interface LyricsProviderQuery {
  /** The host extracted recording credits from a video title; artist can be unknown. */
  parsedTitle?: boolean;
  /** Best matching recording indexes for a video query, in priority order. */
  rankSongs?(songs: Track[]): number[];
  title: string;
  artist: string;
  album: string;
  /** The track's length in milliseconds, 0 when unknown. */
  durationMs: number;
  /** The video's YouTube ID, when the track is or matches a YouTube video; "" when unknown. */
  videoId: string;
}

/**
 * A source of lyrics a plugin provides. Its id is the source's key in the
 * lyrics source order, as "lrclib" is: while the plugin runs, its provider
 * answers that source in the user's order, replacing a built-in fallback.
 * Built-in native sources take precedence over a plugin of the same id.
 *
 * `query` returns the lyrics, or null when the source has none of the track.
 * A rejection is the source being unavailable; set `error.code` to
 * "not-found", "not-found-yet" or "not-asked" when it says which.
 */
export interface LyricsProvider {
  id: string;
  name?: string;
  query(track: Track, query: LyricsProviderQuery): Lyrics | null | Promise<Lyrics | null>;
}

/** The function a plugin's module exports by default. */
export type Activate = (api: MixMusicAPI) => void | (() => void) | Promise<void | (() => void)>;
