# Community themes and plugins

Mixyun's default marketplace reads its catalog from the independent plugin
repository [Shizuku11451/mixyun-plugins](https://github.com/Shizuku11451/mixyun-plugins)
(`registry.json`, with SHA-256 checksums for every file). Users can also
point Settings › Marketplace at any custom HTTPS registry or turn remote
catalog fetching off.

This folder (`community/`) holds the in-repo reference themes and plugins
(such as `sleep-timer` and `spectrum`) used to test the SDK, the registry
tooling (`tools/registry`), and the plugin host. Plugins target Mixyun's
Plugin API v2 (`"api": 2` in `plugin.json`) and are written in TypeScript;
`main` keeps their TypeScript source, and `bun run build:plugins` compiles
them to JavaScript.

## Share a theme or plugin

To publish a community theme or plugin to the default Mixyun marketplace,
submit it to [Shizuku11451/mixyun-plugins](https://github.com/Shizuku11451/mixyun-plugins).

To add or update an in-repo reference add-on here:

1. Follow [docs/themes.md](../docs/themes.md) or
   [docs/plugins.md](../docs/plugins.md), and test it from your add-ons folder.
2. Add its folder under `community/themes/<id>/` (with `theme.json`) or
   `community/plugins/<id>/` (with `plugin.json` and TypeScript source, e.g.
   `index.ts`).
3. List every shipped file in the manifest's `files` array: for a plugin,
   list the compiled JavaScript (`index.js`), not the TypeScript source.
4. Compile plugins, regenerate the registry, and verify it:

   ```sh
   bun install
   bun run build:plugins
   go run ./tools/registry
   go run ./tools/registry -check
   ```

5. Open a pull request against `Shizuku11451/mixyun` with a screenshot.

## What reviewers check

- The manifest is valid, `"api": 2` for plugins, `id` uses lowercase letters,
  digits, and dashes, and `go run ./tools/registry -check` passes.
- `description` explains what the add-on does in one sentence, and `author`
  is set.
- **Themes:** foreground/background contrast meets at least 4.5:1 (`text` on
  `bg`, `accent-text` on `accent`, `tile-text` on tiles), and font stacks end
  with a system fallback family.
- **Plugins:** code is readable (no minified or obfuscated code), declares
  only the permissions it needs (`playback`, `network`, `storage`,
  `notifications`), declares explicit public `hosts` when registering a music
  source, and cleans up in its deactivate callback.
- No add-on impersonates another brand or presents itself as official.
- Keep each add-on folder under 4 MB.

By opening a pull request, you agree that your add-on is licensed under the
[MIT license](../LICENSE-MIT) or the
[GNU General Public License, version 3](../LICENSE-GPL).
