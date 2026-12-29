// The API plugins get, built over the natives of the Go side (native), as
// the web interface's src/plugins/api.ts built it over its own. It returns
// the MixMusicAPI of sdk/index.d.ts, the types published for plugin
// authors, which the type checker holds it to; docs/plugins.md tells how
// to use it. `bun run build:plugins` compiles it to api.js, which the Go
// side runs: a script, not a module, whose value is this function.

type API = import("../../sdk").MixMusicAPI;
type Source = Parameters<API["sources"]["register"]>[0];
type SourceAuth = NonNullable<Source["auth"]>;
type SourceQR = NonNullable<SourceAuth["qr"]>;
type SourceLibrary = NonNullable<Source["library"]>;
type Track = import("../../sdk").Track;
type LyricsProviderQuery = import("../../sdk").LyricsProviderQuery;
type LyricsProvider = import("../../sdk").LyricsProvider;

/** What the Go side gives the API to build on (natives.go). */
interface Natives {
  readonly version: string;
  readonly plugin: string;
  playerState(): ReturnType<API["player"]["state"]>;
  play(): void;
  pause(): void;
  toggle(): void;
  next(): void;
  previous(): void;
  seek(ms: number): void;
  setVolume(volume: number): void;
  playTracks(tracks: Track[], start: number): void;
  playNext(tracks: Track[]): void;
  enqueue(tracks: Track[]): void;
  on(event: string, listener: () => void): () => void;
  analyser(): ReturnType<API["player"]["analyser"]>;
  search(query: string): ReturnType<API["catalog"]["search"]>;
  album(id: string): ReturnType<API["catalog"]["album"]>;
  artist(id: string): ReturnType<API["catalog"]["artist"]>;
  playlist(id: string): ReturnType<API["catalog"]["playlist"]>;
  radio(track: Track): ReturnType<API["catalog"]["radio"]>;
  lyrics(track: Track): ReturnType<API["catalog"]["lyrics"]>;
  isLiked(id: string): boolean;
  setLiked(track: Track, liked: boolean): Promise<void>;
  isDisliked(id: string): boolean;
  setDisliked(track: Track, disliked: boolean): Promise<void>;
  mixes(): ReturnType<API["library"]["mixes"]>;
  createMix(title: string, tracks: Track[]): ReturnType<API["library"]["createMix"]>;
  toast(message: string, tone: string): void;
  navigate(path: string): void;
  theme(): ReturnType<API["ui"]["theme"]>;
  addSidebarItem(id: string, label: string, icon: string, page: string): () => void;
  addPage(name: string, title: string, render: Parameters<API["ui"]["addPage"]>[0]["render"]): () => void;
  addTrackAction(id: string, label: string, run: (track: Track) => void): () => void;
  addWidget(id: string, title: string, render: Parameters<API["ui"]["addWidget"]>[0]["render"]): () => void;
  registerCommand(id: string, title: string, shortcut: string, run: () => void): () => void;
  registerProvider: API["sources"]["registerProvider"];
  registerSource(id: string, name: string, hosts: string[], selectQuality: boolean, search: Source["search"], resolve: Parameters<API["sources"]["register"]>[0]["resolve"], lyrics: ((track: Track) => ReturnType<LyricsProvider["query"]>) | null, album: ((id: string) => unknown) | null, artist: ((id: string) => unknown) | null, playlist: ((id: string) => unknown) | null, radio: ((track: Track) => unknown) | null, suggestions: ((query: string) => unknown) | null,
    status: SourceAuth["status"] | null, signOut: SourceAuth["signOut"] | null,
    start: SourceQR["start"] | null, poll: SourceQR["poll"] | null,
    playlists: SourceLibrary["playlists"] | null, liked: SourceLibrary["liked"] | null,
    roamTags: Source["roamTags"] | null, roam: Source["roam"] | null, home: Source["home"] | null,
    metadata: Source["metadata"] | null, metadataBatch: Source["metadataBatch"] | null,
    availabilityBatch: Source["availabilityBatch"] | null, setLiked: SourceLibrary["setLiked"] | null,
    comments: Source["comments"] | null, likedPage: SourceLibrary["likedPage"] | null, playlistPage: Source["playlistPage"] | null): () => void;
  sourcesSearch(id: string, query: string): Promise<Track[]>;
  registerLyricsProvider(id: string, name: string, query: (track: Track, query: LyricsProviderQuery) => ReturnType<LyricsProvider["query"]>): () => void;
  settings(): ReturnType<API["settings"]["get"]>;
  storageGet(key: string): Promise<string | undefined>;
  storageSet(key: string, value: string): Promise<void>;
  storageDelete(key: string): Promise<void>;
  notify(title: string, body: string): Promise<void>;
  openExternal(url: string): Promise<void>;
  cryptoMd5(data: unknown): string;
  cryptoSha256(data: unknown): string;
  cryptoRandomBytes(n: number): ArrayBuffer;
  cryptoAesEncrypt(data: unknown, key: unknown, iv: unknown, mode: string, padding: boolean): ArrayBuffer;
  cryptoAesDecrypt(data: unknown, key: unknown, iv: unknown, mode: string, padding: boolean): ArrayBuffer;
  cryptoModPow(base: string, exponent: string, modulus: string): string;
  cryptoRsaEncryptNoPadding(data: unknown, modulus: string, exponent: string): ArrayBuffer;
}

(function (native: Natives): API {
  const done = Promise.resolve();
  const call =
    <A extends unknown[]>(fn: (...args: A) => unknown) =>
    (...args: A) => {
      fn(...args);
      return done;
    };
  // The elements a page or a widget shows: plain objects, which plugins may
  // write themselves.
  const elements = {
    text: (text, options) => ({ ...options, type: "text", text: String(text) }),
    heading: (text) => ({ type: "heading", text: String(text) }),
    button: (label, onClick, options) => ({ ...options, type: "button", label: String(label), onClick }),
    link: (label, target) =>
      typeof target === "function" ? { type: "link", label: String(label), onClick: target } : { type: "link", label: String(label), path: String(target) },
    tiles: (children) => ({ type: "tiles", children }),
    tile: (title, onClick, options) => ({ ...options, type: "tile", title: String(title), onClick }),
    row: (children, options) => ({ ...options, type: "row", children }),
    column: (children, options) => ({ ...options, type: "column", children }),
    canvas: (options) => ({ ...options, type: "canvas" }),
    image: (url, options) => ({ ...options, type: "image", url: String(url) }),
    spacer: (size) => ({ type: "spacer", size }),
    toggle: (label, on, onChange) => ({ type: "toggle", label: String(label), on: Boolean(on), onChange }),
    input: (options) => ({ ...options, type: "input" }),
  } satisfies Partial<API["ui"]>;
  const getJSON = async <T,>(key: string, fallback: T): Promise<T> => {
    const raw = await native.storageGet(String(key));
    if (raw == null) return fallback;
    try {
      return JSON.parse(raw);
    } catch {
      return fallback;
    }
  };
  return Object.freeze({
    version: native.version,
    plugin: native.plugin,
    player: Object.freeze({
      state: () => native.playerState(),
      play: call(native.play),
      pause: call(native.pause),
      toggle: call(native.toggle),
      next: call(native.next),
      previous: call(native.previous),
      seek: call((ms: number) => native.seek(Number(ms))),
      setVolume: (volume: number) => native.setVolume(Number(volume)),
      playTracks: call((tracks: Track[], start?: number) => native.playTracks(tracks, Number(start ?? 0))),
      playNext: (tracks: Track[]) => native.playNext(tracks),
      enqueue: (tracks: Track[]) => native.enqueue(tracks),
      on: (event: string, listener: () => void) => native.on(String(event), listener),
      analyser: () => native.analyser(),
    }),
    sources: Object.freeze({
      registerProvider: (id: string, handle: Parameters<API["sources"]["registerProvider"]>[1]) => native.registerProvider(String(id), handle),
      nativeSlots: true as const,
      searchPlaylists: true as const,
      register: ({ id, name, hosts, selectQuality, search, resolve, lyrics, album, artist, playlist, radio, suggestions, auth, library, roamTags, roam, home, metadata, metadataBatch, availabilityBatch, comments, playlistPage }: Source) =>
        native.registerSource(String(id), String(name), hosts.map(String), Boolean(selectQuality), search, resolve, lyrics ?? null,
          album ?? null, artist ?? null, playlist ?? null, radio ?? null, suggestions ?? null,
          auth?.status ?? null, auth?.signOut ?? null, auth?.qr?.start ?? null, auth?.qr?.poll ?? null,
          library?.playlists ?? null, library?.liked ?? null, roamTags ?? null, roam ?? null, home ?? null, metadata ?? null, metadataBatch ?? null, availabilityBatch ?? null, library?.setLiked ?? null, comments ?? null, library?.likedPage ?? null, playlistPage ?? null),
      search: (id: string, query: string) => native.sourcesSearch(String(id), String(query)),
    }),
    catalog: Object.freeze({
      search: (query: string) => native.search(String(query)),
      album: (id: string) => native.album(String(id)),
      artist: (id: string) => native.artist(String(id)),
      playlist: (id: string) => native.playlist(String(id)),
      radio: (track: Track) => native.radio(track),
      lyrics: (track: Track) => native.lyrics(track),
    }),
    library: Object.freeze({
      isLiked: (id: string) => native.isLiked(String(id)),
      setLiked: (track: Track, liked: boolean) => native.setLiked(track, Boolean(liked)),
      isDisliked: (id: string) => native.isDisliked(String(id)),
      setDisliked: (track: Track, disliked: boolean) => native.setDisliked(track, Boolean(disliked)),
      mixes: () => native.mixes(),
      createMix: (title: string, tracks?: Track[]) => native.createMix(String(title), tracks ?? []),
    }),
    ui: Object.freeze({
      toast: (message: string, options?: { tone?: string }) => native.toast(String(message), String(options?.tone ?? "info")),
      navigate: (path: string) => native.navigate(String(path)),
      theme: () => native.theme(),
      addSidebarItem: ({ id, label, icon, page }: Parameters<API["ui"]["addSidebarItem"]>[0]) =>
        native.addSidebarItem(String(id), String(label), String(icon ?? ""), String(page)),
      addPage: ({ name, title, render }: Parameters<API["ui"]["addPage"]>[0]) => native.addPage(String(name), String(title), render),
      addTrackAction: ({ id, label, run }: Parameters<API["ui"]["addTrackAction"]>[0]) => native.addTrackAction(String(id), String(label), run),
      addWidget: ({ id, title, render }: Parameters<API["ui"]["addWidget"]>[0]) => native.addWidget(String(id), String(title), render),
      ...elements,
    }),
    commands: Object.freeze({
      register: ({ id, title, shortcut, run }: Parameters<API["commands"]["register"]>[0]) =>
        native.registerCommand(String(id), String(title), String(shortcut ?? ""), run),
    }),
    lyrics: Object.freeze({
      registerProvider: ({ id, name, query }: Parameters<API["lyrics"]["registerProvider"]>[0]) =>
        native.registerLyricsProvider(String(id), String(name ?? ""), query),
    }),
    settings: Object.freeze({
      get: () => native.settings(),
    }),
    storage: Object.freeze({
      get: (key: string) => native.storageGet(String(key)),
      set: (key: string, value: string) => native.storageSet(String(key), String(value)),
      delete: (key: string) => native.storageDelete(String(key)),
      getJSON,
      setJSON: (key: string, value: unknown) => native.storageSet(String(key), JSON.stringify(value)),
    }),
    notify: (title: string, body: string) => native.notify(String(title), String(body)),
    openExternal: (url: string) => native.openExternal(String(url)),
    crypto: Object.freeze({
      md5: (data: unknown) => native.cryptoMd5(data),
      sha256: (data: unknown) => native.cryptoSha256(data),
      randomBytes: (n: number) => new Uint8Array(native.cryptoRandomBytes(Number(n))),
      aesEncrypt: (data: unknown, key: unknown, iv: unknown = undefined, options: { mode?: string; padding?: boolean } = {}) =>
        new Uint8Array(native.cryptoAesEncrypt(data, key, iv, String(options.mode ?? "cbc"), options.padding !== false)),
      aesDecrypt: (data: unknown, key: unknown, iv: unknown = undefined, options: { mode?: string; padding?: boolean } = {}) =>
        new Uint8Array(native.cryptoAesDecrypt(data, key, iv, String(options.mode ?? "cbc"), options.padding !== false)),
      modPow: (base: string, exponent: string, modulus: string) => native.cryptoModPow(String(base), String(exponent), String(modulus)),
      rsaEncryptNoPadding: (data: unknown, modulus: string, exponent: string) =>
        new Uint8Array(native.cryptoRsaEncryptNoPadding(data, String(modulus), String(exponent))),
    }),
  });
});
