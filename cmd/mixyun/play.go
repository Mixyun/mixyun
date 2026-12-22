package main

import (
	"context"

	"github.com/fzn0x/mixmusic/internal/media"
)

// playTracks plays tracks from i, as the player's PlayTracks does.
func (s *shell) playTracks(tracks []media.Track, i int) {
	// A late first batch must not replace a newer pick from a row or menu.
	s.stopRoamRequest()
	s.p.PlayTracks(tracks, i)
}

// playAll plays a collection, as the player's PlayAll does.
func (s *shell) playAll(tracks []media.Track, shuffled bool) {
	s.p.PlayAll(tracks, shuffled)
}

// playWithRadio plays a track and its radio, as the player does.
func (s *shell) playWithRadio(t media.Track) {
	s.p.PlayWithRadio(t)
}

// playEndless plays a roam's tracks, as the player does.
func (s *shell) playEndless(tracks []media.Track, more func(context.Context) ([]media.Track, error)) {
	s.p.PlayEndless(tracks, more)
}

// playAt plays the queue's entry at i, as the player's PlayAt does.
func (s *shell) playAt(i int) {
	s.p.PlayAt(i)
}

// nextTrack skips to the next track, as the user asks.
func (s *shell) nextTrack() { s.p.Next() }

// prevTrack goes back to the previous track, as the user asks.
func (s *shell) prevTrack() { s.p.Previous() }
