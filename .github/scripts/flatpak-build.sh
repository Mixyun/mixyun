#!/usr/bin/env bash
set -euo pipefail

arch=${1:?missing architecture}
bundle=${2:?missing output bundle}
repo=https://flathub.org/repo/flathub.flatpakrepo
id=io.github.mixyun.mixyun

flatpak info "org.gnome.Sdk/$arch/51"
flatpak info "org.gnome.Platform/$arch/51"
bash .github/scripts/retry.sh 5 flatpak install --system --noninteractive --assumeyes --no-deps \
	flathub "org.freedesktop.Sdk.Extension.node24/$arch/26.08"
xvfb-run --auto-servernum flatpak-builder --repo=repo --disable-rofiles-fuse \
	--force-clean --default-branch=stable --arch="$arch" --ccache \
	flatpak_app "packaging/flatpak/$id.yml"
flatpak build-bundle repo "$bundle" --runtime-repo="$repo" --arch="$arch" "$id" stable
