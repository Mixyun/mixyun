// Command phoneicons draws MixYun's adaptive icon and iOS launch image
// from brand/mark.svg, with transparent padding for the launcher mask.
//
//	go run ./tools/phoneicons
package main

import (
	"flag"
	"image"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

// An icon is a square PNG of the mark on transparency.
type icon struct {
	file  string
	size  int
	width float64
}

// Android launchers mask the middle 72 units of the 108-unit foreground.
// The iOS launch image is displayed at one third of its pixel size.
var icons = []icon{
	{"android-foreground.png", 1024, 0.56},
	{"launch.png", 600, 0.9},
}

func main() {
	brand := flag.String("brand", "brand", "the folder of mark.svg, where the icons go")
	flag.Parse()
	mark, err := readMark(*brand)
	if err != nil {
		log.Fatal(err)
	}
	for _, ic := range icons {
		if err := writePNG(filepath.Join(*brand, ic.file), place(mark, ic.size, ic.width)); err != nil {
			log.Fatal(err)
		}
	}
}

func readMark(dir string) (*ui.SVG, error) {
	data, err := os.ReadFile(filepath.Join(dir, "mark.svg"))
	if err != nil {
		return nil, err
	}
	return ui.ParseSVG(data)
}

// place draws the square mark centred on a transparent canvas.
func place(mark *ui.SVG, size int, width float64) *image.NRGBA {
	span := int(math.Round(float64(size) * width))
	inset := (size - span) / 2
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.Copy(out, image.Pt(inset, inset), mark.Image(span, span, nil), image.Rect(0, 0, span, span), draw.Src, nil)
	return out
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
