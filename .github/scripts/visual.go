package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func read(path string) image.Image {
	file, err := os.Open(path)
	check(err)
	defer file.Close()
	frame, err := png.Decode(file)
	check(err)
	return frame
}

func main() {
	root := os.Args[1]
	files, err := filepath.Glob(filepath.Join(root, "after", "*.png"))
	check(err)
	if len(files) < 30 {
		panic("incomplete visual review")
	}
	fmt.Println("### Visual review · advisory\n\n| View | Changed pixels |\n|---|---:|")
	for _, path := range files {
		name := filepath.Base(path)
		before := read(filepath.Join(root, "before", name))
		after := read(path)
		bounds := before.Bounds().Union(after.Bounds())
		diff := image.NewRGBA(bounds)
		changed := 0
		for row := range bounds.Dy() {
			for column := range bounds.Dx() {
				old := color.RGBAModel.Convert(before.At(column, row))
				current := color.RGBAModel.Convert(after.At(column, row))
				if old != current {
					diff.SetRGBA(column, row, color.RGBA{R: 255, B: 90, A: 255})
					changed++
				}
			}
		}
		file, err := os.Create(filepath.Join(root, "diff", name))
		check(err)
		check(png.Encode(file, diff))
		check(file.Close())
		fmt.Printf("| %s | %.2f%% |\n", name, 100*float64(changed)/float64(bounds.Dx()*bounds.Dy()))
	}
}
