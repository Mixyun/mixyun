package app

// Flathub builds MixYun from source with the manifest of
// packaging/flathub, whose build.sh leaves flathubMarker in the app: the
// release's own .flatpak, packed from the Linux archive, has none. Flathub
// updates its copies, through the desktop's software center, and they run
// the yt-dlp that comes with them, which Flathub updates too.

// flathubMarker is the file only Flathub's build of MixYun has.
const flathubMarker = "/app/share/mixyun/flathub"

// flathubYTDLP is the yt-dlp of Flathub's build, a module of its manifest.
const flathubYTDLP = "/app/bin/yt-dlp"

// bundledYTDLP returns the yt-dlp that comes with this copy of MixYun,
// which it runs instead of downloading one, or "" when it has none.
func bundledYTDLP() string {
	if installKind() == "flathub" {
		return flathubYTDLP
	}
	return ""
}
