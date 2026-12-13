### Get it

| System | Download |
| --- | --- |
| **macOS** 12 and later, Apple silicon and Intel | [`mixmusic-{version}-macos-universal.dmg`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-macos-universal.dmg) |
| **Windows** 10 and 11, x64 | [`mixmusic-{version}-windows-amd64-setup.exe`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-windows-amd64-setup.exe) |
| **Windows** 11 on Arm | [`mixmusic-{version}-windows-arm64-setup.exe`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-windows-arm64-setup.exe) |
| **Windows**, without installing | [`mixmusic-{version}-windows-amd64-portable.zip`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-windows-amd64-portable.zip), or [`-arm64-portable.zip`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-windows-arm64-portable.zip) on Arm |
| **Debian, Ubuntu**, x64 | [`mixmusic-{version}-linux-amd64.deb`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-amd64.deb) |
| **Debian, Ubuntu**, Arm64 | [`mixmusic-{version}-linux-arm64.deb`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-arm64.deb) |
| **Fedora, openSUSE**, x64 | [`mixmusic-{version}-linux-amd64.rpm`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-amd64.rpm) |
| **Fedora, openSUSE**, Arm64 | [`mixmusic-{version}-linux-arm64.rpm`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-arm64.rpm) |
| **Any Linux**, one file | [`mixmusic-{version}-linux-amd64.AppImage`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-amd64.AppImage), or [`-arm64.AppImage`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-arm64.AppImage) on Arm64: make it executable and open it |
| **Any Linux**, sandboxed, x64 | [`mixmusic-{version}-linux-amd64.flatpak`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-amd64.flatpak): `flatpak install ./mixmusic-{version}-linux-amd64.flatpak`, which fetches the GNOME runtime from Flathub the first time |
| **Any Linux**, sandboxed, Arm64 | [`mixmusic-{version}-linux-arm64.flatpak`](https://github.com/{repo}/releases/download/{tag}/mixmusic-{version}-linux-arm64.flatpak): `flatpak install ./mixmusic-{version}-linux-arm64.flatpak`, which fetches the GNOME runtime from Flathub the first time |
| **Android** 8 and later, phones and tablets | [`mixyun-{version}-android.apk`](https://github.com/{repo}/releases/download/{tag}/mixyun-{version}-android.apk), for every chip, or the smaller one of your phone's chip: [`-arm64-v8a.apk`](https://github.com/{repo}/releases/download/{tag}/mixyun-{version}-android-arm64-v8a.apk), nearly every phone since 2017, [`-armeabi-v7a.apk`](https://github.com/{repo}/releases/download/{tag}/mixyun-{version}-android-armeabi-v7a.apk), older and low-cost ones, or [`-x86_64.apk`](https://github.com/{repo}/releases/download/{tag}/mixyun-{version}-android-x86_64.apk), Chromebooks. Open it on the phone, and let the browser install apps when Android asks; the next one installs over it |
| **Any Linux**, x64 or Arm64 | `mixmusic-{version}-linux-<arch>.tar.gz` and [`install.sh`](https://github.com/{repo}/releases/download/{tag}/install.sh) side by side, then `sh install.sh` |
| **Terminal client (`mixyun`)**, Linux, macOS and Windows (x64 & Arm64) | `mixyun-{version}-<os>-<arch>.tar.gz` (or `.zip` on Windows): run `mixyun`. Keep both files together for scripts that use `mixyun-tui` |

**First launch on macOS.** The app is not notarized yet: open it once from System Settings › Privacy & Security › Open Anyway, or run `xattr -dr com.apple.quarantine /Applications/Mixyun.app`.

**First launch on Windows.** The installer is not signed yet: if SmartScreen warns, choose More info › Run anyway.

**Playing music.** NetEase Cloud Music plays as it is; sign in to it in Settings › Accounts for your library and its higher qualities. Spotify needs Premium, and an app of your own, which the [setup guide](https://github.com/{repo}/blob/{tag}/docs/spotify.md) walks through.

Verify downloads with `SHA256SUMS`.
