# The audio engine

- **`internal/audio`** is Mixyun's audio engine: two decks, each a
  goroutine that reads a track, Opus in WebM with `webm` and `opus`, AAC
  in MP4 with `mp4`, `aac` and `resample`, or the AAC of a live stream's
  packed audio, its ID3 tags passed over, which has no length and can't
  seek, or a file of the music on this computer (`pcm.go`): FLAC with
  `flac`, Opus and Vorbis in Ogg with `ogg`, `opus` and jfreymuth/vorbis,
  MP3 with go-mp3, the delay and padding of its LAME tag dropped, and
  WAV, each converted to 48 kHz and mixed down to stereo, as its first
  bytes tell, and decodes it into
  a ring the audio thread plays from, at 48 kHz, each turning a
  track louder than -14 LKFS down to it, from the loudness its `Measured`
  source tells (Even loudness), and the preamp, equalizer, levelling
  compressor, volume and analyser of the web player Mixyun had, ported
  from Chromium's Web Audio, which they match sample for sample. A deck
  plays its track faster or slower at its own pitch by WSOLA
  (`stretch.go`), the waveform-similarity overlap-add of Verhelst and
  Roelands, between its ring and the mix; at 1× it plays the ring as it
  is, as a live stream always plays, with nothing ahead of its live edge
  to play faster. The six channels of 5.1 surround stretch alike, each
  window found on the mix of them all. A deck fails in the words of the
  web player's audio element, but a read of a `Local` source, a file on
  this computer or a download, that fails is the file's failure ("Can't
  read the file"), not the network's.
  A deck passes over the parts of its track the player tells the engine
  of by URL (`SetSkips`, `skip.go`), as the sponsor reads and intros
  SponsorBlock marks (#548), from its own position, on the audio thread:
  as it reaches one, it holds silent until the engine's loop seeks past
  it, so that a quantum of the part at most is heard, minimized or not.
  A deck that starts in one, as Load, Preload and Crossfade start a track,
  starts at its end, with no gap, and Load takes a preload that did; one
  that reaches a part that reaches within a second of the end ends there.
  A part marked on a track more than 2 s longer or shorter is left out,
  as is one under a second, and those that overlap or touch are joined
  (`Spans`). Each is passed over once a play, so that seeking back into
  one plays it, and the events hear of each (`SkipEvents`).
  `MIXMUSIC_STRETCH_WAV=<dir> go test ./internal/audio -run StretchListen`
  writes the test files at each speed, to listen to. `Stretches`
  decodes stretches of a file as a deck plays them, from the frame a seek
  plays from, mixed down to mono, for measuring rather than playing:
  where a song starts in its music video, to time its lyrics (#565).
  `MIXMUSIC_LIVE=1 go test ./internal/audio -run Live` plays songs of both
  codecs, and a 24/7 live stream, as the app finds them on YouTube,
  against ffmpeg's decode. `Probe` tells whether a deck plays a file, and
  how long, reading little of it, for the index of the music on this
  computer: of an MP3, the frames its Xing, Info or VBRI header counts,
  less its LAME tag's delay and padding, else its first frame's bitrate
  and its size. With ffmpeg on the PATH, the tests play a file of each
  kind it makes against its decode.
  `internal/audio/output` plays it on the system's output, without cgo:
  through WASAPI on Windows, an Audio Queue on macOS, and PulseAudio,
  which PipeWire serves too, or ALSA on Linux. `Devices` lists the
  output devices (`devices.go` puts together what each system tells, so
  that tests give it what a system would), and a stream whose `Options`
  name one plays on it while it's there, checks every second that it
  still is, plays on the default device meanwhile, and tells `Moved`
  each time it moves. `internal/app/outputdevice.go` keeps the device
  Settings › Audio › Output chose, opens the engine's outputs on it, has the
  engine open its output again (`Engine.ReopenOutput`) when the choice
  changes, and tells the windows when the device goes away and comes
  back. The player bar's device button and `outputChoices` and
  `outputMenu` in `cmd/mixyun/outputdevice.go` show the choice.
  `MIXMUSIC_AUDIO=1 go test ./internal/audio/output -run TestStream`
  plays on the default device by its ID, and on one that isn't there;
  on Linux it moves a stream between a null sink that `pactl` adds and
  takes away, and the default sink. On Windows it also hears
  what a process and its children play, through WASAPI's
  process loopback, and on macOS 14.2 and later what a process plays,
  through a Core Audio process tap: `internal/app`'s listener hears
  Spotify there, in Mixyun's webview, or the Spotify app on Windows,
  into a `Tap`, the analyser of the engine for audio outside it, which
  the visualizer and the plugins' analyser read while Spotify plays. It
  hears only while they read it; on macOS, which asks the user once, the
  tap is of WebKit's GPU process ([Spotify here](spotify-here.md#macos)).
  On phones and tablets it plays through `internal/phoneaudio`, a native
  module of Mixyun's own (#884): on iOS and iPadOS an `AVAudioEngine`,
  whose player node plays the periods, in the audio session of music, and
  on Android an `AudioTrack` of float stereo, for music. `phone.go` runs
  the stream as a desktop's runs, periods of 10 ms held 40 ms ahead, and
  its `Delay` is what the module holds and the system's latency;
  `phone_test.go` runs it with a fake of the module, on any system.
  `Devices` lists the phone alone, as its system routes its audio, so the
  windows offer no choice of device there (`onPhone`). A phone call, or
  another app's audio, stops iOS's engine: the module's `Write` returns
  `ErrInterrupted`, and the stream's failure wraps `output.ErrInterrupted`,
  which `internal/app` passes on as `audio.ErrInterrupted`: the engine
  pauses with no error, and the next Play opens a new output, which the
  media session asks once the call ends (#888). A change of the route, as
  to headphones, stops the engine too: the module starts it again. MyGo's native
  modules are experimental: a release of MyGo may change the code it
  generates in `internal/phoneaudio`, so go.mod and bun.lock pin MyGo to
  one version, and a pull request that upgrades it passes CI's Android and
  iOS builds before it merges.
- **`internal/volume`** has the volume's curves, which Settings › Playback › Advanced
  › Volume chooses between (#383): Natural, each tenth of the slider 6 dB
  down to -40 dB, and Linear, whose gain is the slider's position. The
  player keeps the position, as settings.json does whatever the curve
  (`Saved`, `Of`). The app gives the engine the curve
  (`Engine.SetVolumeCurve`, in `applyEngine`), Spotify's page in Mixyun
  the gain of the position on it (`hereDevice.gain`), and a Spotify
  Connect device the square root of that gain (`connectPercent`). As the
  curve changes, the player sends the device that plays the volume again.
