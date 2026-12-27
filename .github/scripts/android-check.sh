#!/usr/bin/env bash
# Opens MixMusic in Android's emulator, which the Android job starts, and
# checks it there with phone-check.sh (#885). The APK is the build of
# e2e.go, debuggable: only such a build takes the environment from its
# launch, and lets run-as read its files and write them.
#
# Then it plays a song of the phone's own music, and checks the phone's
# media session (#888): it shows the song, playing, from a service in the
# foreground, with its notification, pauses and plays again as its
# controls ask, and plays on with the screen off and Android idle.
#
#   bash .github/scripts/android-check.sh mixmusic-e2e.apk
set -euo pipefail

apk=$1
aapt2=$(ls "$ANDROID_HOME"/build-tools/*/aapt2 | sort -V | tail -n 1)
pkg=$("$aapt2" dump packagename "$apk")

rm -f emulator-crashed
diagnostics="android-diagnostics/${2:-primary}"
mkdir -p "$diagnostics"
system=''
failed=0
crashed() {
	local current reason
	if ! timeout 5 adb get-state >/dev/null 2>&1; then
		reason='ADB device unavailable'
	else
		current=$(timeout 5 adb shell pidof system_server 2>/dev/null | tr -d '\r') || return 1
		[[ -n "$system" && -n "$current" && "$current" != "$system" ]] || return 1
		reason="system_server restarted ($system -> $current)"
	fi
	echo "::warning::$reason"
	echo "$reason" >emulator-crashed
	echo "$reason" >"$diagnostics/reason.txt"
}
ended() {
	local code=$?
	if (( code != 0 && failed == 0 )) && [[ ! -e emulator-crashed ]]; then
		crashed || true
	fi
	if [[ -n ${logger:-} ]]; then
		kill "$logger" 2>/dev/null || true
		wait "$logger" || true
	fi
	if (( code != 0 )); then
		timeout 5 adb devices -l >"$diagnostics/devices.txt" 2>&1 || true
		cp -f mixmusic-android*.png "$diagnostics/" 2>/dev/null || true
		printf 'Android (%s): %s\n' "$diagnostics" "$(cat emulator-crashed 2>/dev/null || echo 'check failed; inspect logs')" >>"${GITHUB_STEP_SUMMARY:-/dev/null}"
	fi
	exit "$code"
}
trap ended EXIT
system=$(timeout 10 adb shell pidof system_server | tr -d '\r')
adb logcat -v threadtime -s mygo Go AndroidRuntime ActivityManager libc DEBUG SurfaceFlinger >"$diagnostics/logcat.txt" 2>&1 &
logger=$!

adb install -r "$apk"
# Music sources come from marketplace plugins: install the fixture
# providers so a fresh install can read the phone's music offline.
adb shell mkdir -p /data/local/tmp/mixmusic-providers/files /data/local/tmp/mixmusic-providers/youtube-music
for id in files youtube-music; do
	adb push ".github/scripts/providers/$id/plugin.json" "/data/local/tmp/mixmusic-providers/$id/plugin.json" >/dev/null
	adb push ".github/scripts/providers/$id/index.js" "/data/local/tmp/mixmusic-providers/$id/index.js" >/dev/null
	adb shell "run-as $pkg mkdir -p files/Mixyun/addons/plugins/$id"
	adb shell "run-as $pkg cp /data/local/tmp/mixmusic-providers/$id/plugin.json /data/local/tmp/mixmusic-providers/$id/index.js files/Mixyun/addons/plugins/$id/"
done
providers=$(mktemp)
printf '{"enabledPlugins":["files","youtube-music"]}\n' >"$providers"
adb push "$providers" /data/local/tmp/mixmusic-providers/settings.json >/dev/null
rm -f "$providers"
adb shell "run-as $pkg mkdir -p files/Mixyun"
adb shell "run-as $pkg cp /data/local/tmp/mixmusic-providers/settings.json files/Mixyun/settings.json"
# A socket of the abstract namespace, which adb forwards to: the app's
# files are out of adb's reach.
adb shell am start -W -n "$pkg/dev.mygo.MyGoActivity" --es mygo.env MYGO_AUTOMATION=@mixmusic
adb forward tcp:9000 localabstract:mixmusic
bash .github/scripts/phone-check.sh tcp:localhost:9000 mixmusic-android.png \
	adb shell run-as "$pkg" cat files/Mixyun/logs/mixmusic.log

status=0
fail() {
	if (( failed == 0 )) && crashed; then exit 1; fi
	echo "::error::$1"
	failed=1
}

# session prints MixMusic's media session, as Android tells it. The
# emulator can be busy enough during boot that dumpsys takes several seconds.
session() {
	local all code
	all=$(timeout 25 adb shell dumpsys media_session) || {
		code=$?
		printf 'dumpsys media_session exited %s\n' "$code" >>"$diagnostics/media-session.log"
		if [[ $code != 124 ]] || crashed >&2; then
			return 1
		fi
		echo '::warning::Reading the Android media session timed out. Retrying once on the same emulator.' >&2
		all=$(timeout 25 adb shell dumpsys media_session) || {
			printf 'retry exited %s\n' "$?" >>"$diagnostics/media-session.log"
			return 1
		}
	}
	grep -A 30 -F "$pkg/MixMusic" <<<"$all" || true
}

# state tells whether the session's state is $1: 3 plays and 2 is paused,
# which Android prints as 3 or as PLAYING(3).
state() {
	local s
	s=$(session) || return 2
	grep -Eq "PlaybackState \{state=([A-Z_]+\()?$1[,)]" <<<"$s"
}

# position prints where the song is, in milliseconds, as the session last
# told: at its pause, where it paused.
position() {
	local s
	s=$(session)
	grep -Eo 'PlaybackState \{state=[^,]*, position=[0-9]+' <<<"$s" | grep -Eo '[0-9]+$' | sed -n 1p || true
}

# waitstate waits up to $2 seconds for the session's state $1. A read
# that times out while the emulator is busy is retried until the deadline,
# unless the emulator has crashed.
waitstate() {
	local rc deadline=$((SECONDS + $2))
	while (( SECONDS < deadline )); do
		if state "$1"; then
			return 0
		else
			rc=$?
		fi
		if (( rc == 2 )); then
			if [[ -e emulator-crashed ]]; then
				fail 'Cannot read Android media session.'
				exit 1
			fi
		fi
		sleep 1
	done
	return 1
}

# The phone's music: Android's Music folder, which MixMusic reads once the
# user lets it (#902), as pm grant does here, with a minute and a half of a
# quiet tone.
adb shell am force-stop "$pkg"
python3 - <<'EOF'
import math, struct, wave
rate = 44100
with wave.open("Tone.wav", "wb") as w:
    w.setnchannels(1)
    w.setsampwidth(2)
    w.setframerate(rate)
    w.writeframes(b"".join(struct.pack("<h", int(3000 * math.sin(2 * math.pi * 440 * i / rate))) for i in range(rate * 90)))
EOF
home=$(adb shell run-as "$pkg" pwd | tr -d '\r')/files
adb shell mkdir -p /sdcard/Music
adb push Tone.wav /sdcard/Music/Tone.wav >/dev/null
adb shell pm grant "$pkg" android.permission.READ_MEDIA_AUDIO

# MixMusic plays it, muted, as its captures play (capture.go): the phone's
# own output plays it all the same.
adb shell am start -W -n "$pkg/dev.mygo.MyGoActivity" --es mygo.env "'MIXMUSIC_CAPTURE=$home/capture
MIXMUSIC_CAPTURE_ROUTES=act:wait:10s|act:mute|act:local'"
if waitstate 3 90; then
	# An output that can't play fails at once, and pauses the engine:
	# still playing a while later, it plays.
	sleep 5
	state 3 || fail "The phone's media session stopped playing: the output failed."
	grep -q 'description=Tone' <<<"$(session)" || fail "The phone's media session doesn't show the song."
	grep -q 'isForeground=true' <<<"$(adb shell dumpsys activity services "$pkg")" ||
		fail "MixMusic plays with no service in the foreground."
	grep -q "pkg=$pkg" <<<"$(adb shell dumpsys notification --noredact)" ||
		fail "Android shows no notification of MixMusic's media session."
	adb shell cmd statusbar expand-notifications || true
	sleep 2
	adb exec-out screencap -p >mixmusic-android-session.png || echo "::warning::No screenshot of the notification."
	adb shell cmd statusbar collapse || true
	# The controls: the notification's buttons, headphones' and a car's
	# send these.
	adb shell cmd media_session dispatch pause || fail "Android couldn't send the media key pause."
	waitstate 2 30 || fail "The phone's media controls didn't pause MixMusic."
	before=$(position)
	adb shell cmd media_session dispatch play || fail "Android couldn't send the media key play."
	waitstate 3 30 || fail "The phone's media controls didn't play MixMusic again."
	# The screen off, and Android idle, as a phone in a pocket: the service
	# in the foreground plays on. Paused after, the song is 20 s further.
	adb shell dumpsys battery unplug || true
	adb shell input keyevent KEYCODE_SLEEP
	adb shell dumpsys deviceidle force-idle || echo "::warning::Android didn't go idle."
	sleep 20
	adb shell dumpsys deviceidle unforce || true
	adb shell dumpsys battery reset || true
	adb shell input keyevent KEYCODE_WAKEUP
	adb shell cmd media_session dispatch pause || fail "Android couldn't send the media key pause."
	if waitstate 2 30; then
		after=$(position)
		echo "The song was at ${before:-?} ms, and ${after:-?} ms after 20 s with the screen off."
		if [ -z "$before" ] || [ -z "$after" ]; then
			fail "The phone's media session has no position."
		elif [ $((after - before)) -lt 15000 ]; then
			fail "MixMusic played $(((after - before) / 1000)) s of 20 with the screen off: Android stopped it."
		fi
	else
		fail "The phone's media controls didn't pause MixMusic with the screen off."
	fi
else
	fail "The phone's media session never played the phone's music."
fi
echo "MixMusic's media session:"
session
adb shell am force-stop "$pkg"
echo "MixMusic's log:"
adb shell run-as "$pkg" cat files/Mixyun/logs/mixmusic.log || true
[ "$failed" = 0 ] || status=1

# What Android logged of MixMusic, a crash's report among it. With the
# emulator gone, logcat would wait for it until the job's time ran out.
if timeout 5 adb get-state >/dev/null 2>&1; then
	timeout 60 adb logcat -d -s mygo Go AndroidRuntime >logcat.txt || true
else
	echo "The emulator is gone, and Android's log with it." >logcat.txt
fi
if [ "$status" != 0 ]; then
	echo "Android's log of MixMusic:"
	cat logcat.txt
fi
exit "$status"
