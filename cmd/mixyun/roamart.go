package main

import (
	"bytes"
	"embed"
	"image/jpeg"
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/artwork"
	"github.com/fzn0x/mixmusic/internal/netease"
)

//go:embed roamart/*.jpg
var roamArtFS embed.FS

// roamArtFiles maps each Roam tag (and RoamLiked) to its bundled
// representative image under roamart/.
var roamArtFiles = map[string]string{
	netease.RoamLiked: "liked.jpg",
	"70后":             "era-70s.jpg",
	"80后":             "era-80s.jpg",
	"90后":             "era-90s.jpg",
	"00后":             "era-00s.jpg",
	"华语":              "lang-mandarin.jpg",
	"欧美":              "lang-western.jpg",
	"日语":              "lang-japanese.jpg",
	"韩语":              "lang-korean.jpg",
	"粤语":              "lang-cantonese.jpg",
	"流行":              "genre-pop.jpg",
	"摇滚":              "genre-rock.jpg",
	"民谣":              "genre-folk.jpg",
	"电子":              "genre-electronic.jpg",
	"说唱":              "genre-rap.jpg",
	"R&B/Soul":        "genre-rnb.jpg",
	"爵士":              "genre-jazz.jpg",
	"古典":              "genre-classical.jpg",
	"轻音乐":             "genre-light.jpg",
	"古风":              "genre-gufeng.jpg",
	"金属":              "genre-metal.jpg",
	"后摇":              "genre-postrock.jpg",
}

type roamArtKey struct {
	tag      string
	phosphor bool
}

var (
	roamArtMu     sync.Mutex
	roamArtColors = map[roamArtKey]ui.Color{}
)

// roamAccent extracts the representative image's accent once per tag and
// artwork treatment. A zero color signals that there is no usable image.
func roamAccent(tag string, phosphor bool) ui.Color {
	name, ok := roamArtFiles[tag]
	if !ok {
		return ui.Color{}
	}
	key := roamArtKey{tag: tag, phosphor: phosphor}
	roamArtMu.Lock()
	defer roamArtMu.Unlock()
	if accent, ok := roamArtColors[key]; ok {
		return accent
	}
	accent := readRoamAccent(name, phosphor)
	roamArtColors[key] = accent
	return accent
}

func readRoamAccent(name string, phosphor bool) ui.Color {
	raw, err := roamArtFS.ReadFile("roamart/" + name)
	if err != nil {
		return ui.Color{}
	}
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return ui.Color{}
	}
	if phosphor {
		img = phosphorize(img)
	}
	return colRGBA(artwork.Pick(img))
}
