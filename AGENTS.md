# AGENTS.md

MixYun began as a fork of MixMusic (fzn0x/mixmusic). Its own
repository is `origin`: mixyun/mixyun.

## Landing changes

For the maintainer's routine work (UI polish, copy, small fixes and
other low-risk changes), group related edits and run focused local checks.
Render visible changes when practical. Once checks pass, push the tested
commit directly to `origin/main` without a PR or a separate approval step.

Verify `origin` and start from the latest `origin/main`. Use a separate
worktree for concurrent work or a dirty checkout. Include only the task's
changes. If main advances, replay the task commits on the new tip and
repeat the affected checks. Never force-push main.

Use a branch and a PR for major features, broad refactors, changes to
playback core, audio decoding, data migrations or account security,
external contributions, and whenever the user requests a PR. Push the
branch to `origin` and open the PR against `mixyun/mixyun`'s `main`.
Merge only after the user explicitly approves the PR and CI (`ci.yml`,
including Go on Linux, Windows and macOS) passes for the current head.

Let remote CI run in the background. Report local checks, the commit or PR
link and any pending checks, then continue with the next task. Follow CI
through completion when the user requests monitoring or a merge.

## MixMusic

MixYun no longer follows MixMusic: its commits are not reviewed or ported,
and there is no `upstream` remote to fetch. Built-in music sources are
YouTube Music, Spotify, Navidrome, Jellyfin, WebDAV NAS, and local files on
every platform it ships; additional streaming platforms (such as NetEase
Cloud Music, QQ Music, Kugou, and Bilibili) are distributed as plugins via
the independent marketplace (`mixyun/plugins`).
