# AGENTS.md

Mixyun began as a fork of MixMusic (fzn0x/mixmusic). Its own
repository is `origin`: Shizuku11451/mixyun.

## Landing changes

Every change reaches `main` through a pull request, never by pushing `main`:

1. Commit on a branch, never on `main`.
2. Push the branch to `origin`: `git push -u origin <branch>`.
3. Open the pull request against the fork's `main`, naming the repository:
   `gh pr create --repo Shizuku11451/mixyun --base main --head <branch>`.
4. Wait for CI (`ci.yml`, Go on Linux, Windows and macOS) to pass and for the
   user to review and explicitly approve the pull request, then merge. Never
   merge on your own just because CI is green. `main` has no branch protection:
   neither a red CI nor an unapproved pull request is blocked automatically, so
   check both first.

## MixMusic

Mixyun no longer follows MixMusic: its commits are not reviewed or ported,
and there is no `upstream` remote to fetch. Built-in music sources are
YouTube Music, Spotify, Navidrome, Jellyfin, WebDAV NAS, and local files on
every platform it ships; additional streaming platforms (such as NetEase
Cloud Music, QQ Music, Kugou, and Bilibili) are distributed as plugins via
the independent marketplace (`Shizuku11451/mixyun-plugins`).
