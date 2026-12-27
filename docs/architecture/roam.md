# Roam and recommendations

Mixyun's built-in multi-source Roam is split into pure ranking logic,
multi-source candidate aggregation, and UI state:

- **`internal/recommend`** implements the local taste profile (`profile.go`)
  and three-mode ranking (`rank.go`) with no UI or network dependencies:
  - Signals (`like` +2, `favorite` +3, `complete` +1, `skip` -0.8, `dislike` -4)
    accumulate for tracks, artists, and genres using dual exponential decay
    (`ShortHalfLife = 7d`, `LongHalfLife = 180d`, combined as `0.6*Long + 0.4*Short`).
  - Modes (`RoamFamiliar`, `RoamBalanced`, `RoamExplore`) rank candidate
    pools, emit `recommend.Choice` entries with `Score`, `Tier` (`replay`,
    `familiar`, `discovery`, `recent`, `skipped`), and a human-readable
    `Reason`, and diversify artist ordering.
- **`internal/app/roam.go` & `internal/app/roam_catalog.go`** persist the
  local profile in `roam.json` (learning off by default, excluded from cloud
  sync and backups), expose export/forget/clear operations, and gather
  candidates concurrently with an eight-second per-source timeout. Personal
  Roam combines indexed files, NAS, playlists, history and enabled sources'
  likes. Related tracks use a seed from that same source via radio or artist
  search. The desktop mix never sends mode names or genre tags to providers.
- Library likes and play counts inform ranking without writing to the profile.
  Explore favors unheard tracks near liked genres and artists, with a bonus
  for new artists. Balanced aims for two discoveries per familiar track.
  Without genre tags, new songs can gain up to 1.5 points from artists
  sharing local playlists with liked artists. With learning enabled, repeated
  adjacent plays in separate sessions also count. Links are recomputed from
  the library in memory. Familiar halves this bonus.
  Recent recommendations and quick skips move back. Recording keys group
  feedback across uploads. The queue excludes earlier recordings before
  taking each batch of 20.
  Personal Roam keeps discovery and familiar slots in their ranked positions.
  For each kind of slot it compares the leading songs of up to 24 distinct
  artist and source pairs. Within one point of the top score it prefers a
  different primary artist from the previous song, including the queue tail
  on refill. Recent and quick-skipped songs keep their fallback order.
- **`cmd/mixyun/roam.go`** previews up to ten indexed picks without consuming
  recommendation history. The slider changes the next ranking. Start and
  restart explicitly replace the queue. During playback the page shows
  feedback controls, reasons and the upcoming queue.

### Optional source metadata

Sources may return fields from `TrackMetadata` inline. During personal Roam,
`metadataBatch(ids)` receives up to five source-local IDs, or `metadata(id)`
runs for up to two IDs per source. A shared 1.5 second timeout covers this
phase. The registry retains up to 1,024 results per loaded source in memory
and drops them on account changes or unload. Previews only read the cache.
Genre aliases affect ranking while original labels remain available for
explanations. Language and release decade contribute at most half a point
for discoveries once three likes have values for that dimension. General
tags are kept separate from genre. Old file and NAS entries pick up the
new fields on their next scan, even when their size or ETag is unchanged.

Personal Roam interleaves likes and candidates within each source's lookup
budget. Only explicit `moods` contribute to mood matching. At least two
recordings must support a mood. Each contributes its decayed feedback clamped
to ±1, with a +1 fallback for library likes. Averaging distinct candidate
moods limits the effect on a discovery to ±0.5. Missing moods are neutral.

### Playback access

Personal Roam checks up to 60 uploads in rank order, including alternative
recordings from the candidate pool. Source callbacks receive only their own
native IDs. The shared timeout is two seconds. Definitive answers expire in
30 minutes and are invalidated at account change and unload. Preview uses
cached access only. Free, VIP, purchased and otherwise confirmed full streams
rank equally. Trial, restricted and unavailable uploads are excluded. Unknown
uploads receive a small penalty and still require normal playback resolution.

With autoplay enabled the player starts the next batch with five items left.
It discards pending results on queue replacement or a source revision change.
Playback errors retain the user's automatic source fallback setting.
