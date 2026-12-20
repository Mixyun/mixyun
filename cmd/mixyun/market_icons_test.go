package main

import "testing"

func TestMarketSourceIcons(t *testing.T) {
	for _, source := range []string{"netease", "qqmusic", "kugou", "bilibili", " NETEASE "} {
		if marketSourceIcon(source) == nil {
			t.Errorf("source %q has no brand icon", source)
		}
	}
	for _, source := range []string{"", "remaining-time", "unknown"} {
		if got := marketSourceIcon(source); got != nil {
			t.Errorf("source %q resolved to %v, want the default puzzle icon", source, got)
		}
	}
}
