package main

import (
	"context"
	"errors"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

type nasSearchResults struct {
	index  *app.NASLibrary
	query  string
	tracks []media.Track
}

func (s *shell) nasIndex() *app.NASLibrary {
	return fetch(s, "nas-index", s.svc.Accounts.NASLibrary).value
}

func (s *shell) nasMatches(query string) []media.Track {
	if !s.sourceOn(media.SourceNAS) {
		return nil
	}
	index := s.nasIndex()
	if index == nil {
		return nil
	}
	if s.nasResults.index != index || s.nasResults.query != query {
		s.nasResults = nasSearchResults{index: index, query: query, tracks: index.Search(query)}
	}
	return s.shownResults(media.SearchResults{Tracks: s.nasResults.tracks}).Tracks
}

func (s *shell) nasScanButton(c *ui.Context, account app.NASAccount) {
	if s.nasScanCancel != nil {
		if s.button(c, "nas-stop-scan", locales.LibraryCancel(), false).Clicked() {
			s.nasScanCancel()
		}
		return
	}
	if !s.button(c, "nas-scan", locales.ComputerSettingsRescan(), false).Clicked() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.nasScanCancel = cancel
	go func() {
		defer cancel()
		index, err := s.svc.Accounts.ScanNAS(ctx, account)
		s.update(func() {
			s.nasScanCancel = nil
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					s.notes = append(s.notes, notice(locales.AccountSettingsNasFailure()))
				}
				return
			}
			s.loads["nas-index"] = &loaded[*app.NASLibrary]{done: true, value: index}
			s.nasResults = nasSearchResults{}
		})
	}()
}

func (s *shell) nasLibrary(c *ui.Context, index *app.NASLibrary) {
	ui.Row(c).Gap(12).Children(func() {
		if s.nasScanCancel != nil {
			ui.Text(c, locales.ComputerScanningTitle())
		}
		s.nasScanButton(c, index.Account)
	})
	if len(index.Tracks) > 0 {
		s.trackList(c, "nas-library", index.Tracks, trackListOptions{album: true})
	}
}
