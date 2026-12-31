# AGENTS.md

Use `origin` (`Mixyun/mixyun`) for host changes, issues and PRs.
The marketplace lives in `Mixyun/plugins`. Skip routine fetches, reviews
and ports from any legacy `upstream` remote.

The website and Chinese guides at https://mixyun.cc/ live in `Mixyun/website`.
Keep the English technical docs here. For changes to settings, the SDK or
user workflows, check the corresponding Chinese guides against current source
and link related website changes in the PR.

## Music sources and plugins

The host embeds themes (`builtin/embed.go`). Install music sources through
the marketplace. Check the configured registry for available packages and
the running plugin registry for active sources. Keep source packages and
their release checksums in the marketplace repository.

- Provider plugins use `api.sources.registerProvider` and the
  `sources.provider` permission. The host keeps recording IDs and manages
  accounts. This path covers Spotify, YouTube Music, YouTube, Navidrome,
  Jellyfin, WebDAV NAS, local files and podcasts. Check `settings.MusicSources`
  in `internal/settings/customize.go` for supported keys. At runtime,
  `WithProviders` in `internal/pluginsources/providers.go` derives availability
  from live registrations, overriding legacy source preferences.
- Other sources such as NetEase Cloud Music, QQ Music, Kugou and Bilibili
  use `api.sources.register`. Follow the registration and validation paths
  in `internal/plugins/sources.go` and `internal/pluginsources`. Preserve
  permission checks, allowed hosts and source-specific recording IDs.
- When changing the public plugin API, update the host implementation,
  `internal/plugins/api.ts`, `sdk/index.d.ts` and `docs/plugins.md` together.

## Implementation and checks

- Keep shared behavior in `internal/app` and playback in `internal/player`.
  Check affected callers in the MyGo desktop and Android UI (`cmd/mixyun`)
  and the terminal client (`cmd/mixyun-tui`). Follow nearby Go conventions
  and run `gofmt` on changed Go files.
- Reuse the current layout's widgets and theme tokens. Follow
  `docs/design-system.md` for sizing, contrast and input. Check affected
  layouts at narrow and wide widths with Chinese and English text. Use
  `MIXYUN_RENDER` with the relevant render test for visual verification.
- Put UI strings in the locale catalogs. Run `bunx mygo generate` after
  editing messages and verify with `bash .github/scripts/catalogs.sh`.
- Run the affected Go packages or focused tests with offline fixtures.
  For performance work, compare the same workload before and after.
  Distinguish simulated results from live service or device checks.
- Follow `CONTRIBUTING.md` for commit conventions and broader checks. Add a
  `changelog.d` fragment for user-visible changes and check it with
  `go run ./tools/changelog -check`.

## Landing changes

For the maintainer's routine work (UI polish, copy, small fixes and
other low-risk changes), group related edits and run focused local checks.
Render visible changes when practical. Once checks pass, push the tested
commit directly to `origin/main` without a PR or a separate approval step.

Check the branch, working tree and remotes first. Start new work from
the latest `origin/main`. Continue an existing PR on its branch. Use a
separate worktree for concurrent work or unrelated local edits. Include
only the task's changes. If main advances before a direct push, replay
the task commits on the new tip and repeat the affected checks. Never
force-push main.

Use a branch and a PR for major features, broad refactors, changes to
playback core, audio decoding, data migrations or account security,
external contributions, and whenever the user requests a PR. Push the
branch to `origin` and open the PR against `main` in `Mixyun/mixyun`.
Merge only after the user explicitly approves the PR and CI (`ci.yml`,
including Go on Linux, Windows and macOS) passes for the current head.

Let remote CI run in the background. Report local checks, the commit or PR
link and any pending checks, then continue with the next task. Follow CI
through completion when the user requests monitoring or a merge.
