#!/usr/bin/env bash
# Exercise a real output stream on the runner's virtual device, then check
# system media controls. A missing device must not turn into a green skip.
set -euo pipefail

if [ "$RUNNER_OS" = Linux ]; then
	# Keep the PulseAudio null sink awake between low-latency streams.
	pacat --latency-msec=10 --format=s16le --rate=48000 --channels=2 /dev/zero &
	keepalive=$!
	trap 'kill "$keepalive" 2>/dev/null || true' EXIT
	sleep 2
fi

MIXMUSIC_AUDIO=1 go run ./tools/gotest ./internal/audio/... -run 'TestStream|TestStartStop|TestRenderPanic|TestEngineOnTheDevice' -count=1 -v | tee audio.log
if grep -q -- '--- SKIP' audio.log; then
	echo 'A test skipped: the runner has no audio device.'
	exit 1
fi

if [ "$RUNNER_OS" = Linux ]; then
	bash .github/scripts/apt-install.sh dbus
	[ -f "$RUNNER_TEMP/apt-skipped" ] && exit 0
	set -- dbus-run-session --
else
	set --
fi
"$@" go run ./tools/gotest ./internal/nowplaying/ ./internal/portal/ -run 'TestMPRIS|TestNowPlaying|TestBackgroundPortal' -count=1 -v | tee controls.log
if grep -q -- '--- SKIP' controls.log; then
	echo 'A media control test skipped.'
	exit 1
fi
