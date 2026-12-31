# Marketplace
<!-- docs: group=using order=80 -->

The MixYun marketplace distributes community themes, utility plugins, music-source plugins, and lyrics providers: install them, enable plugins, verify what a plugin asks for, configure custom HTTPS registries, and reload add-ons.

Themes and plugins are add-ons: a theme sets MixYun's colours, typefaces and corners, and a plugin adds music sources, lyrics providers, pages, commands, track actions, and widgets. MixYun's default marketplace reads the registry published from [mixyun/plugins](https://github.com/mixyun/plugins) and verifies every downloaded file against its SHA-256 checksum when the registry supplies checksums.

## Open the marketplace

- **Marketplace** in the sidebar, the store icon;
- **Theme marketplace** in [Settings › Appearance](look-and-feel.md#themes) ›
  Theme, or **get plugins** in [Settings › Plugins](settings.md#plugins);
- **Marketplace** in the [command palette](settings.md#the-command-palette)
  (<kbd>Ctrl</kbd> <kbd>K</kbd>, <kbd>⌘</kbd> <kbd>K</kbd> on macOS).

The **Themes** and **Plugins** tabs show the number of items in each.
Choose a built-in or local theme by clicking its card, even offline.
The active theme has an accent outline. Each community card shows a
preview, name, version, author and description. Plugin cards also list
requested permissions.

![The marketplace's themes: the Themes and Plugins pivots, "Made by the community, reviewed in the open", and the cards of Neon Nights and Paper Mint, each with its tile colours, its version and author, a line on what it is, and Install](shots/marketplace.webp)

The marketplace reads the configured HTTPS registry (by default `https://mixyun.cc/market/registry.json`) when you open it, and caches it for ten minutes. Refresh the page (<kbd>F5</kbd>, <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>R</kbd> on macOS) to fetch it again sooner. You can point the marketplace at any custom HTTPS registry URL, verify a registry before switching, or turn off remote catalog fetching while keeping installed add-ons and built-in sources working.

The index, icons and plugin files come from the same host. If you used the previous official Workers address, MixYun switches to the new address and can update those plugins in place. Custom registries and the remote marketplace switch keep their settings.

## Install a theme

Choose **install** on its card. Once it's installed, a toast says so, with
**use it**, which wears the theme; the card has **use it** too, while you
wear another theme. Installed themes work with every
[layout](look-and-feel.md#layouts) in Settings › Appearance.

While your themes follow the computer's light or dark mode, "use it" makes
it the theme of the mode the computer is in now.

## Install and enable a plugin

![The marketplace's plugins: the cards of Sleep Timer and Spectrum, each with its version and author, a line on what it does, what it asks for, as "Asks for playback, storage", and Install](shots/plugin.webp)

1. Choose **install** on the plugin's card. MixYun asks first:

   > Plugins can control the player, change your library and reach the
   > internet, whatever they ask for. Install plugins from authors you
   > trust.

   followed by what the plugin asks for.
2. Once a plugin is installed, the toast offers **enable**. A plugin
   doesn't run until you enable it. Music-source plugins are enabled as
   they install instead.
3. A music-source plugin that supports account sign-in shows its account
   state or **QR sign-in** on its marketplace card. If it is not installed
   yet, its card offers **install and sign in**: MixYun installs and
   enables the plugin and opens its QR code on the marketplace, so you
   can sign in without opening Settings › Accounts. Plugins that offer
   QR sign-in before they run, such as NetEase Cloud Music, QQ Music and
   Bilibili, show that combined button; any plugin whose source declares
   QR sign-in gets the same sign-in button once installed.
   To switch accounts, choose **Sign out** on the card or in
   **Settings › Plugins** and confirm. The plugin stays installed and
   enabled. Server connections offer **Disconnect** instead.
4. To enable or turn off an installed plugin later, use its switch in
   Settings › Plugins. Enabling it there asks you to trust it first, as
   installing does.

A plugin that fails to start says why, in a notice and on its row in
Settings › Plugins ("failed:" and the reason); **reload** tries it again. A
card that says "made for an older MixYun" is a plugin written for API v1
(the old web interface), which doesn't run until its author updates it to
Plugin API v2.

## What a plugin can do

A plugin runs in an isolated JavaScript engine (Sobek) inside MixYun,
not in a browser. Through the [Plugin API v2](plugins.md#the-api), it can:

- register **music sources** (`api.sources.register`) that integrate natively
  into Settings › Accounts and the marketplace card (including QR sign-in),
  Home shelves, unified Search, Library source tabs and merged
  favorites/playlists, Roam, and the terminal client (`mixyun`);
- register **lyrics providers** (`api.lyrics.registerProvider`) that join
  MixYun's lyrics source order and per-track lyrics picker;
- add **pages**, with an item of their own in the sidebar;
- add **commands** to the command palette, with keys you can change in
  Settings › Shortcuts, under "plugins";
- add **actions** to the menu of every track;
- add **widgets** to the now playing page, under the lyrics;
- control the **player** and the queue, read what plays, and read the
  spectrum of its sound;
- search enabled sources, read albums, artists, playlists, radios and lyrics;
- read and change your **liked and disliked songs** and your mixes;
- read your **settings**, but not change them;
- show toasts and **desktop notifications**, open web pages in your browser,
  reach the **internet** (with `fetch`, cookie access, and `api.crypto`),
  and keep up to 1 MB of its own **storage**.

What it draws, it draws in your theme's colours and type. Everything it
added goes when you turn it off.
[How MixYun works](how-it-works.md#themes-plugins-and-the-marketplace)
tells how plugins run, and
[the add-ons' part of the architecture](architecture/addons.md) shows the
code.

### What it asks for

A plugin's card and the question before you enable it list what it asks
for:

| It asks for | What it does |
|---|---|
| `playback` | controls the player, and likes or dislikes a track |
| `network` | talks to the internet |
| `notifications` | shows desktop notifications |
| `storage` | keeps values between runs |

These tell you what the plugin does, and MixYun enforces them: a plugin
that asks for `playback` can control the player and like or dislike a track
(which changes the queue when skipping disliked songs is on), one that asks
for `network`
can reach the internet through `fetch`, the catalog, lyrics and music
sources, one that asks for `storage` can keep values, and one that asks for
`notifications` can show desktop notifications. Calls without the matching
permission fail. MixYun still asks you to trust a plugin before enabling it,
and the community's reviewers read every line of it before it reaches the
marketplace.

## Update and remove

- When the marketplace has a newer version of an add-on you have, its card
  says **update to** and the version.
- **remove**, on a card, removes the add-on. If it was your theme,
  [Mix](look-and-feel.md#the-built-in-themes) takes its place; a plugin
  stops first.
- In Settings › Plugins, the trash button beside a plugin removes it, after
  asking.
  The plugin and its files are deleted; what it stored stays.
- Built-in themes say "built in", and can't be removed.

## Reload add-ons

**Reload add-ons**, in the command palette, finds the themes and plugins
in your add-ons folders again, reads your
[colour file](look-and-feel.md#colours-from-a-file) again, and starts
again the plugins that failed. **reload** in Settings › Plugins does the
same. Run it after you put an add-on in a folder yourself, or change one.

The folders are in MixYun's
[data folder](data-and-privacy.md#the-data-folder), `addons/themes` and
`addons/plugins`: **open themes folder** in Settings › Appearance › Theme
and **open plugins folder** in Settings › Plugins open them.

## Make your own, and share it

- [Themes](themes.md) lists every colour, font and corner a theme sets,
  and shows a complete one.
- [Plugins](plugins.md) documents the plugin API, with its types, and how
  to try a plugin from the plugins folder.
- [the marketplace repository's README](https://github.com/mixyun/plugins/blob/main/README.md)
  tells how to share yours: you add its folder in a pull request, and once
  it's merged, it shows in everyone's marketplace.
