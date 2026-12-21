package app

import (
	"errors"

	"github.com/fzn0x/mixmusic/internal/media"
)

// RecordingChoice belongs to a platform track ID. Group keys and representative
// tracks can change as more sources answer a progressive search.
type RecordingChoice struct {
	Preferred bool `json:"preferred,omitempty"`
	Separate  bool `json:"separate,omitempty"`
}

func (a *App) RecordingChoice(id string) RecordingChoice {
	if a == nil || a.recordings == nil {
		return RecordingChoice{}
	}
	return a.recordings.Get()[id]
}

func (a *App) RecordingRevision() uint64 {
	if a == nil || a.recordings == nil {
		return 0
	}
	return a.recordings.Version()
}

// PreferRecording changes only the preference among these matched versions.
// An empty ID clears the preference without removing any corrections.
func (a *App) PreferRecording(ids []string, preferred string) error {
	return a.recordings.Update(func(choices *map[string]RecordingChoice) error {
		if *choices == nil {
			*choices = make(map[string]RecordingChoice)
		}
		found := preferred == ""
		for _, id := range ids {
			if id == "" {
				continue
			}
			if (*choices)[id].Separate {
				continue
			}
			if id == preferred {
				(*choices)[id] = RecordingChoice{Preferred: true}
				found = true
			} else {
				delete(*choices, id)
			}
		}
		if !found {
			return errors.New("preferred track is outside this recording group")
		}
		return nil
	})
}

func (a *App) SeparateRecording(id string, separate bool) error {
	if id == "" {
		return media.ErrBadID
	}
	return a.recordings.Update(func(choices *map[string]RecordingChoice) error {
		if *choices == nil {
			*choices = make(map[string]RecordingChoice)
		}
		choice := (*choices)[id]
		choice.Separate = separate
		if choice == (RecordingChoice{}) {
			delete(*choices, id)
		} else {
			(*choices)[id] = choice
		}
		return nil
	})
}

func (s playerServices) RecordingAllowed(id string) bool   { return !s.a.RecordingChoice(id).Separate }
func (s playerServices) RecordingPreferred(id string) bool { return s.a.RecordingChoice(id).Preferred }
