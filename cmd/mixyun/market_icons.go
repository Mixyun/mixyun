package main

import (
	"embed"
	"strings"

	"github.com/egoist/mygo/ui"
)

// NetEase and Bilibili marks are from Simple Icons. QQ Music and Kugou
// artwork is from their App Store listings (414603431 and 472208016).
//
//go:embed marketicons/*.svg marketicons/*.jpg
var marketIconFiles embed.FS

var marketSourceIcons = map[string]ui.ImageSource{
	"netease":  loadMarketIcon("netease.svg"),
	"qqmusic":  loadMarketIcon("qqmusic-app.jpg"),
	"kugou":    loadMarketIcon("kugou-app.jpg"),
	"bilibili": loadMarketIcon("bilibili.svg"),
}

func loadMarketIcon(name string) ui.ImageSource {
	data, err := marketIconFiles.ReadFile("marketicons/" + name)
	if err != nil {
		panic(err)
	}
	icon, err := ui.DecodeImage(data)
	if err != nil {
		panic(err)
	}
	return icon
}

func marketSourceIcon(source string) ui.ImageSource {
	return marketSourceIcons[strings.ToLower(strings.TrimSpace(source))]
}
