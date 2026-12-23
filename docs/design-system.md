# Desktop catalog design
<!-- docs: group=inside order=70 -->

Use the current `look` in `cmd/mixyun` and its `tokens()` in `tokens.go`.
The examples below cover finding a recording, choosing a version and
playing it from Search or a collection. Keep the layout's display font,
capitalization, corner treatment and density.

## Reading order and space

- Use `TypeTitle` for a compact page heading, `TypeSubtitle` for a section
  or an empty collection, `TypeBody` for the primary action or track name,
  `TypeSmall` for artists and `TypeCaption` for version details. The type
  sizes already include the user's scale.
- Use `Space1`–`Space2` inside related controls, `Space3`–`Space4` between
  controls and `Space5`–`Space6` between sections. Compact density adjusts
  these values. Use `RadiusSm` for rows and `RadiusMd` for cards.
- Subtract the rail, open panel and both page gutters before deciding which
  columns fit. In `tracks.go`, reserve the title, artist and source picker
  first. In a narrow search, move plays beside the artist if they fit.
  Keep source and quality in the expanded versions. Use the same height
  for rendered versions and the virtual list's offscreen estimates.
- Keep album and playlist covers square. Let actions wrap and keep the
  scrolled header's Play and Shuffle wired to the same collection.

## Feedback and input

- Pair `text` and `muted` with the page surface, `selectedText` and
  `selectedSub` with `selected`, and `accentText` with `accent`. Give an
  unavailable source a text explanation alongside the danger color.
- Use `buttonBase`, `iconButton` and `button` for keyboard focus and press
  feedback. Keep the menu visible on keyboard focus as well as hover.
  Give a compact source count its full accessible label and expanded state.
  Preserve stable keys as results arrive, and phone tap and swipe actions.
- Use the shared motion durations (150, 260 and 420 ms). Respect `k.moves()`
  for optional transitions. Selection, focus and errors must remain visible
  with motion disabled.
- During a search, keep successful sources playable. Show progress beside
  each pending source and retry beside its error. Offer an empty message
  once results are complete. In an empty library, explain how to add music.

## Review paths

1. Start with no likes. Search, expand two sources, play one and like it.
   Check the transition from the empty library to a playable row.
2. Open a populated library, filter a playlist, sort, open an album and
   play from the scrolled header. Check keyboard focus and the queue order.

Compare the same data at 1280 × 820 with default text and 780 × 820 with
130% text. Repeat with a side panel open and a failing source. Record
which checks used simulated results and which used a live player.
