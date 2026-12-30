# Sync between computers
<!-- docs: group=using order=78 -->

MixYun can keep the library, the settings and the history of your
computers in step through a private GitHub repository or a WebDAV folder. There is
no server of MixYun's and no new account: the repository is yours, a
private one costs nothing, and its history is a backup you can go back
in.

## Set it up

In **Settings › Cloud sync**, choose **GitHub**:

1. Create a [private repository](https://github.com/new?visibility=private&name=mixyun-sync)
   on GitHub. It can stay empty.
2. Create a [fine-grained token](https://github.com/settings/personal-access-tokens/new?name=MixYun+sync&description=Syncs+MixYun+between+computers&expires_in=366&contents=write)
   for that repository alone, with **Contents** set to **Read and write**.
   The link fills it in for a year, the longest GitHub allows; choose the
   repository under **Repository access**.
3. Paste the repository (`owner/name`, or its address) and the token, and
   choose **connect**.

Do the same on each computer, with the same repository. A token for each
computer is best: one you revoke then stops one computer alone.

- MixYun refuses a **public** repository, which would publish your
  library and history.
- The token is kept in the system's credential store, as the other
  sign-ins are, never in the repository or in `settings.json`.
- An empty repository is filled from the first computer. When the
  repository already holds another computer's data, MixYun tells what each
  side gives the other, and asks before merging. On that first merge,
  where a setting differs, the repository's is kept, so a computer just set
  up doesn't put its defaults over your settings.

## WebDAV

Export a local backup first. Create a dedicated private folder on a trusted
server, then choose **WebDAV** in **Settings › Cloud sync**. Enter the
folder's final HTTPS URL, username and app password. Redirects and URLs
containing credentials or query parameters are not accepted. The password
is kept separately in the system credential store, bound to that folder and
user. Stop syncing before switching services.

MixYun uses Basic authentication over TLS. The server must enforce
`If-None-Match` and `If-Match` and return strong ETags on GET. A conflicting
write is retried after merging the latest data. Each change transfers one
complete `mixyun-sync-v1.json` snapshot (64 MiB encoded limit). A first
write may create this file before the response can be verified. Stop sync
if the server cannot supply a strong ETag. Never use a public folder:
the snapshot is not encrypted at rest and includes listening history and
add-ons. For rollback use a separate ZIP backup or server version history.
This does not mount the folder as a music source.

## What syncs

| Syncs | Stays on each computer |
|---|---|
| Your settings, but those below | Your music folders and downloads folder, the audio output, the Spotify device, yt-dlp and the JavaScript runtime, the colour file, the cache sizes, the stream overlay port, and the volume |
| Your liked and disliked songs, your mixes and their covers, the artists and shows you follow, your recent searches | Your sign-ins and tokens |
| Your history and every play the stats count | The caches, the downloads, `bin/` and the index of your music files |
| Where you left podcast episodes | |
| The queue, unless you turn off **Sync the queue** | |
| Your themes and plugins, with what plugins keep | |

These are the parts a [backup](settings.md#cloud-sync) holds, kept in the GitHub
repository as plain files, so its history shows what changed. Files over
50 MB stay out.

## When it syncs

- As MixYun **starts**, before it opens your library, for 4 seconds at
  most: a slow network doesn't hold it longer.
- A few seconds after your **library, settings or a mix's cover change**,
  and every quarter of an hour, while MixYun runs. New plays and podcast
  places go with the next sync.
- As MixYun **quits**, once it saved everything, for 5 seconds at most,
  when anything changed.
- When you choose **sync now**.

While MixYun runs, the **queue** and your **add-ons** wait: they sync as
it starts and quits, since MixYun loads them as it starts. With
**Sync the queue** on, quitting on one computer and starting on another
carries on where you left off.

On GitHub each sync is one commit, named after the computer. A sync that
cannot reach the server changes nothing here and waits for the next attempt.

## How changes merge

MixYun keeps a copy of the last sync in the data folder, in `sync-base`,
and merges what each side changed since, so that nothing is lost when two
computers change things between syncs:

- **Likes, dislikes, follows, searches and history** merge song by song: a
  song liked on one computer and another liked on the other are both
  liked; one unliked on one computer is unliked on both. A song is liked
  or disliked, not both: this computer's choice stands.
- **Mixes** merge by mix, and their songs one by one, in order: songs
  added on both computers are all kept, and a song removed on one is
  removed, unless the other changed it. Where both renamed a mix, the name
  of the one changed last wins.
- **Plays** are kept from both computers, each once, in the order they
  played. Clearing the history on one clears what it had.
- **Podcast places**: the place changed last wins.
- **Settings** merge setting by setting: one changed on both computers
  takes the value of the computer that changed it last.
- **Anything else** changed on both computers, as a plugin's file, keeps
  the copy changed last; the other is kept in the data folder, in
  `sync-conflicts`, and Settings › General says which.

## Stop, or go back

- **Stop syncing** forgets the token and the copy of the last sync. The
  repository and this computer's data stay as they are.
- To go back to an earlier state, revert the commits after it on GitHub.
  The next sync of each computer takes it in.
- A token that expired, or that you revoked on GitHub, stops the computer
  that uses it: Settings › General then says GitHub doesn't take it. Stop
  syncing, and connect again with a new token.
