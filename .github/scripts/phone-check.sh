#!/usr/bin/env bash
# Checks MixYun as it opens on a phone: in Android's emulator
# (android-check.sh), from a build with MyGo's automation (e2e.go). MixYun on a phone starts without what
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

# MixYun listens once it runs: its first start copies its resources first.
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
	echo "::error::MixYun never listened for automation at $socket."
	"$@"
	exit 1
fi

# Check each navigation destination
# by its stable key, independent of theme capitalization and locale.
navigation() {
	local icon
	for icon in home shuffle library search; do
		grep -Eq "\[tab\].* key=phone-tab-$icon( |$)" snapshot.txt || return 1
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
	fail "MixYun's log couldn't be read."
fi
echo "MixYun's log:"
cat app.log
if grep -n -e 'mixyun: tray:' -e 'mixyun: media key' -e 'mixyun: global shortcut' \
	-e "mixyun: the taskbar's buttons" -e "mixyun: the keypad's +" -e 'mixyun: registering mixyun links' \
	-e 'mixyun: updating yt-dlp' -e 'mixyun: updated yt-dlp' -e "mixyun: can't play" \
	-e 'later instances cannot hand their command line over' app.log; then
	fail "MixYun's log has, above, what a phone leaves out or must not fail at."
fi
exit "$failed"
