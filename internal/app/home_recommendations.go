package app

import (
	"context"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/pluginsources"
)

// HomeForYou is the opt-in track shelf from each source. Other Home shelves
// (including charts and playlist cards) never enter the personal mix.
const HomeForYou = "for-you"

// PluginHome checks only the provider's own recommendations, independently
// of every other Home request. A failed check leaves availability unknown.
func (c *Catalog) PluginHome(ctx context.Context, entry pluginsources.Entry) ([]media.Shelf, error) {
	reg := c.a.PluginSources()
	ctx, cancel := context.WithTimeout(ctx, roamSourceTimeout)
	defer cancel()
	shelves, err := reg.Home(ctx, entry.Source)
	if err != nil {
		return nil, err
	}
	if !entry.Current(reg) {
		return nil, pluginsources.ErrAccountChanged
	}
	if entry.Availability {
		for i, sh := range shelves {
			if sh.Key != HomeForYou {
				continue
			}
			var ids []string
			for _, it := range sh.Items {
				if it.Track != nil {
					_, id, err := media.ParseID(it.Track.ID)
					if err == nil {
						ids = append(ids, id)
					}
				}
			}
			probe, stop := context.WithTimeout(ctx, 1500*time.Millisecond)
			states := reg.Availability(probe, entry.Source, ids, true)
			stop()
			shelves[i].Items = slices.DeleteFunc(sh.Items, func(it media.Item) bool {
				if it.Track == nil {
					return false
				}
				_, id, _ := media.ParseID(it.Track.ID)
				switch states[id] {
				case "restricted", "preview", "unavailable":
					return true
				}
				return false
			})
		}
	}
	if !entry.Current(reg) {
		return nil, pluginsources.ErrAccountChanged
	}
	return slices.DeleteFunc(shelves, func(sh media.Shelf) bool { return len(sh.Items) == 0 }), nil
}

// HomeRecommendations ranks the feeds already loaded by Home without
// contacting a source or consuming any of the next roam batch.
func (c *Catalog) HomeRecommendations(ctx context.Context, feeds [][]media.Track) ([]media.Track, error) {
	candidates := interleave(roamAccessBudget, feeds...)
	choices, err := c.a.rankRoam(ctx, RoamPersonal, c.filterRoam(candidates, nil), nil, nil, roamBatchSize, false)
	if err != nil {
		return nil, err
	}
	tracks := make([]media.Track, len(choices))
	for i, ch := range choices {
		tracks[i] = ch.Track
	}
	return tracks, nil
}
