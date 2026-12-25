package main

import (
	"context"
	"errors"

	"github.com/egoist/mygo/style"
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

func (s *shell) nasScanButton(account app.NASAccount, index *app.NASLibrary) {
	// Upgrade old indexes only when browsing NAS. Consume the request once
	// so a failed or cancelled scan waits for a manual retry.
	if index != nil && index.Account == account && index.NeedsArtworkScan && s.sourceOn(media.SourceNAS) {
		index.NeedsArtworkScan = false
		if s.nasScanCancel == nil {
			s.startNASScan(account, s.svc.Accounts.ScanNAS)
		}
	}
	if s.nasScanCancel != nil {
		s.button("nas-stop-scan", locales.LibraryCancel(), false).OnClick(func() {
			s.nasScanCancel()
		})
		return
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if !s.button("nas-scan", locales.ComputerSettingsRescan(), false).Clicked() {
		return
	}
	s.startNASScan(account, s.svc.Accounts.ScanNAS)
}

// startNASScan starts one scan with a token of its own, so a late
// completion cannot clear a newer scan's handle or publish its result.
func (s *shell) startNASScan(account app.NASAccount, scan func(context.Context, app.NASAccount) (*app.NASLibrary, error)) {
	ctx, cancel := context.WithCancel(context.Background())
	token := new(int)
	s.nasScanCancel = cancel
	s.nasScanToken = token
	go func() {
		defer cancel()
		index, err := scan(ctx, account)
		s.update(func() {
			if s.nasScanToken != token {
				return
			}
			s.nasScanCancel = nil
			s.nasScanToken = nil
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

func (s *shell) nasLibrary(index *app.NASLibrary) {
	ui.Row().Style(style.Gap(12)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.nasScanCancel != nil {
			ui.Text(locales.ComputerScanningTitle())
		}
		s.nasScanButton(index.Account, index)
	})
	if len(index.Tracks) > 0 {
		s.trackList("nas-library", index.Tracks, trackListOptions{art: true, album: true})
	}
}
