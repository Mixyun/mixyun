package app

import (
	"context"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/recommend"
)

const roamAccessBudget = 60

// Probe the highest-ranked uploads first. Cached decisions also apply to
// alternate uploads and later candidates, including in offline previews.
func (a *App) roamAccess(ctx context.Context, candidates []media.Track, ranked []recommend.Choice, key func(media.Track) string, online bool) map[string]string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	groups := map[media.Source][]string{}
	reg := a.PluginSources()
	for _, entry := range reg.List() {
		if entry.Availability {
			groups[entry.Source] = nil
		}
	}
	states := map[string]string{}
	// Include alternate uploads in the same check before recording deduplication.
	alternatives := make(map[string][]int)
	for i, t := range candidates {
		k := key(t)
		alternatives[k] = append(alternatives[k], i)
	}
	checked := map[string]bool{}
	for _, ch := range ranked {
		if len(checked) >= roamAccessBudget {
			break
		}
		for _, index := range alternatives[key(ch.Track)] {
			t := candidates[index]
			if len(checked) >= roamAccessBudget {
				break
			}
			src, id, err := media.ParseID(t.ID)
			if err != nil || checked[t.ID] {
				continue
			}
			if _, ok := groups[src]; ok || online && (src == media.SourceFile || src == media.SourceNAS) {
				groups[src] = append(groups[src], id)
				checked[t.ID] = true
			}
		}
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	for src, ids := range groups {
		if len(ids) == 0 {
			continue
		}
		wg.Go(func() {
			var result map[string]string
			switch src {
			case media.SourceFile, media.SourceNAS:
				result = a.roamFileAccess(ctx, src, ids)
			default:
				result = reg.Availability(ctx, src, ids, online)
			}
			mu.Lock()
			for id, state := range result {
				states[media.ID(src, id)] = state
			}
			mu.Unlock()
		})
	}
	wg.Wait()
	for _, track := range candidates {
		src, id, err := media.ParseID(track.ID)
		if err != nil || src == media.SourceFile || src == media.SourceNAS {
			continue
		}
		if _, _, plugin := media.ParsePluginSource(src); plugin {
			if _, ok := groups[src]; !ok {
				states[track.ID] = "unknown"
				continue
			}
		}
		if _, ok := groups[src]; ok && states[track.ID] == "" {
			state := reg.Availability(ctx, src, []string{id}, false)[id]
			if state == "" {
				state = "unknown"
			}
			states[track.ID] = state
		}
	}
	return states
}

func (a *App) roamFileAccess(ctx context.Context, src media.Source, ids []string) map[string]string {
	result := map[string]string{}
	if src == media.SourceFile {
		if a.localFiles == nil {
			return result
		}
		for _, id := range ids {
			if ctx.Err() != nil {
				break
			}
			trackID := media.ID(src, id)
			if a.localFiles.Missing(trackID) {
				result[id] = "unavailable"
				continue
			}
			if path, ok := a.localFiles.FileOf(trackID); ok {
				if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
					result[id] = "unavailable"
				}
			}
		}
		return result
	}
	if a.nasStore.secret == nil {
		return result
	}
	login, err := a.nasStore.Load()
	if err != nil {
		return result
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		if !strings.Contains(id, ".") {
			continue
		}
		req, _, err := nasRequestForFile(login, media.ID(src, id))
		if err != nil {
			result[id] = "unavailable"
			continue
		}
		req.Method = http.MethodHead
		res, err := nasClient(a.nasTransport, req.URL, req.fingerprint).Do(req.WithContext(ctx))
		if err != nil {
			break
		}
		res.Body.Close()
		switch res.StatusCode {
		case http.StatusNotFound, http.StatusGone, http.StatusForbidden, http.StatusUnauthorized:
			result[id] = "unavailable"
		case http.StatusMethodNotAllowed, http.StatusNotImplemented:
			return result
		}
	}
	return result
}
