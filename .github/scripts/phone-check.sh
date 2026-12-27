#!/usr/bin/env bash
# Checks Mixyun as it opens on a phone: in Android's emulator
# (android-check.sh), from a build with MyGo's automation (e2e.go). MixMusic on a phone starts without what
# belongs to computers (#885), so:
#
#   - its main window exposes the four navigation tabs to MyGo's automation, as a screen
#     reader reads it;
#   - its log has nothing of what phones leave out: the tray, the global
#     shortcuts and media keys, the taskbar's buttons, the keypad's +, the
#     links' registration, yt-dlp kept current; nor that it can't play, nor
#     that the single instance lock takes no later starts.
#
# It saves a screenshot of the window, and prints the window's elements and
# the log.
#
#   bash .github/scripts/phone-check.sh <socket> <screenshot.png> <command printing the log...>
#
# The socket is MYGO_AUTOMATION's, as mygo-automation's --socket takes it.
set -uo pipefail

if [ $# -lt 3 ]; then
	echo "usage: phone-check.sh <socket> <screenshot.png> <command printing the log...>" >&2
	exit 2
fi
socket=$1
shot=$2
shift 2
failed=0
fail() {
	echo "::error::$1"
	failed=1
}

# MixMusic listens once it runs: its first start copies its resources first.
opened=0
for _ in $(seq 90); do
	if mygo-automation open --socket "$socket"; then
		opened=1
		break
	fi
	if [[ $1 == adb ]]; then timeout 5 adb get-state >/dev/null || exit 1; fi
	sleep 2
done
if [ "$opened" = 0 ]; then
	echo "::error::MixMusic never listened for automation at $socket."
	"$@"
	exit 1
fi

# A fresh install has an empty queue. Check each navigation destination
# by its stable key, independent of theme capitalization and locale.
navigation() {
	local path
	for path in / /roam /library /search; do
		grep -Eq "\[tab\].* key=tab-$path( |$)" snapshot.txt || return 1
	done
}
for _ in $(seq 60); do
	mygo-automation snapshot >snapshot.txt 2>&1
	navigation && break
	if [[ $1 == adb ]]; then timeout 5 adb get-state >/dev/null || exit 1; fi
	sleep 2
done
cat snapshot.txt
navigation || fail "The main window is missing one or more navigation tabs."
mygo-automation screenshot "$shot" || echo "::warning::No screenshot of the window."
mygo-automation close

if ! "$@" >app.log 2>&1; then
	fail "MixMusic's log couldn't be read."
fi
echo "MixMusic's log:"
cat app.log
if grep -n -e 'mixmusic: tray:' -e 'mixmusic: media key' -e 'mixmusic: global shortcut' \
	-e "mixmusic: the taskbar's buttons" -e "mixmusic: the keypad's +" -e 'mixmusic: registering mixmusic links' \
	-e 'mixmusic: updating yt-dlp' -e 'mixmusic: updated yt-dlp' -e "mixmusic: can't play" \
	-e 'later instances cannot hand their command line over' app.log; then
	fail "MixMusic's log has, above, what a phone leaves out or must not fail at."
fi
exit "$failed"
