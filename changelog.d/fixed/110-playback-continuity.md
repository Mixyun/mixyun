- Refresh expired playback addresses mid-stream when the audio version
  matches. Recheck the queue before preloading or crossfading, and try a
  matching local recording after an offline stall when enabled (#110).
- Reuse valid plugin preloads for the next track. Discard stale audio on
  changes to the queue, effective quality, plugin account or output (#110).
