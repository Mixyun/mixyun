// Package bilibili reads public video search results and DASH audio tracks.
package bilibili

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

const site = "https://www.bilibili.com/"

var videoID = regexp.MustCompile(`^BV[0-9A-Za-z]{10}$`)
var highlight = regexp.MustCompile(`</?em(?: class="keyword")?>`)
var ErrUnavailable = errors.New("Bilibili: no playable audio available")

// ErrPartUnavailable is a video asked from a CID its pages no longer hold:
// playing another page in its place could play a different recording.
var ErrPartUnavailable = errors.New("Bilibili: this part is no longer in the video")

// A bare BV identifies the default part. Explicit parts use the stable CID
// so reordering the pages cannot change which recording plays.
func splitID(id string) (string, int64, error) {
	bv, raw, part := strings.Cut(id, ".")
	if !videoID.MatchString(bv) {
		return "", 0, media.ErrBadID
	}
	if !part {
		return bv, 0, nil
	}
	cid, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || cid <= 0 || strconv.FormatInt(cid, 10) != raw {
		return "", 0, media.ErrBadID
	}
	return bv, cid, nil
}

func ValidID(id string) bool {
	_, _, err := splitID(id)
	return err == nil
}

var client = &http.Client{Timeout: 12 * time.Second}

func get(ctx context.Context, path string, values url.Values, out any) error {
	_, err := request(ctx, api+path, values, "", out)
	return err
}

func duration(text string) int {
	seconds := 0
	for i, field := range strings.Split(text, ":") {
		n, err := strconv.Atoi(field)
		if err != nil || n < 0 || n > 99999 || (i > 0 && n >= 60) || seconds > 35000 {
			return 0
		}
		seconds = seconds*60 + n
	}
	return seconds
}

func track(id, title, author, pic string, seconds int, plays int64) media.Track {
	bv, _, _ := strings.Cut(id, ".")
	t := media.Track{
		ID: media.ID(media.SourceBilibili, id), Source: media.SourceBilibili,
		Title: title, Artists: []media.Ref{{Name: author}}, DurationMs: seconds * 1000,
		Plays: plays, URL: site + "video/" + bv + "/",
	}
	t.Artwork = artwork(pic)
	return t
}

func artwork(pic string) []media.Image {
	if strings.HasPrefix(pic, "//") {
		pic = "https:" + pic
	}
	if u, err := url.Parse(pic); err == nil && strings.HasSuffix(u.Hostname(), ".hdslb.com") && (u.Scheme == "http" || u.Scheme == "https") {
		u.Scheme = "https"
		return []media.Image{{URL: u.String(), Width: 640, Height: 400}}
	}
	return nil
}

func Search(ctx context.Context, query string) (media.SearchResults, error) {
	query = strings.TrimSpace(query)
	var out media.SearchResults
	if query == "" {
		return out, nil
	}
	if videoID.MatchString(query) {
		tracks, err := parts(ctx, query)
		out.Tracks = tracks
		return out, err
	}
	var data struct {
		Result []struct {
			Type string `json:"result_type"`
			Data json.RawMessage
		}
	}
	if err := get(ctx, "web-interface/search/all/v2", url.Values{"keyword": {query}}, &data); err != nil {
		return out, err
	}
	seen := map[string]bool{}
	for _, group := range data.Result {
		if group.Type != "video" {
			continue
		}
		var videos []struct {
			BVID, Title, Author, Pic, Duration string
			Play                               int64
		}
		if err := json.Unmarshal(group.Data, &videos); err != nil {
			return out, err
		}
		for _, v := range videos {
			if !videoID.MatchString(v.BVID) || seen[v.BVID] {
				continue
			}
			seen[v.BVID] = true
			title := html.UnescapeString(highlight.ReplaceAllString(v.Title, ""))
			out.Tracks = append(out.Tracks, track(v.BVID, title, v.Author, v.Pic, duration(v.Duration), v.Play))
		}
	}
	return out, nil
}

type page struct {
	CID            int64
	Page, Duration int
	Part           string
}
type video struct {
	BVID, Title, Pic string
	Owner            struct{ Name string }
	Pages            []page
	Stat             struct{ View int64 }
}

func view(ctx context.Context, bv string) (video, error) {
	var v video
	if err := get(ctx, "web-interface/view", url.Values{"bvid": {bv}}, &v); err != nil {
		return v, err
	}
	if v.BVID != bv {
		return v, ErrUnavailable
	}
	// Every reader of a video's pages takes the first that plays: the
	// metadata of a bare BV, its default CID and the pages listed. The API
	// may list them in another order, repeat a CID or name a broken page,
	// and none of that can be left to each reader to decide.
	v.Pages = orderedPages(v.Pages)
	if len(v.Pages) == 0 {
		return v, ErrUnavailable
	}
	return v, nil
}

// orderedPages is pages in page order, each CID once, without the pages that
// name none: a video's pages as its metadata and playback both read them.
func orderedPages(pages []page) []page {
	pages = slices.Clone(pages)
	slices.SortStableFunc(pages, func(a, b page) int { return a.Page - b.Page })
	seen := make(map[int64]bool, len(pages))
	out := pages[:0]
	for _, part := range pages {
		if part.CID <= 0 || part.Page <= 0 || seen[part.CID] {
			continue
		}
		seen[part.CID] = true
		out = append(out, part)
	}
	return out
}

// Start is where playing a video's pages starts for id, a bare BV or BV.CID:
// the page whose CID it names, else the first page of a bare BV. When it
// names a CID the pages no longer hold, Start fails with ErrPartUnavailable
// rather than playing whatever page now has that number.
func Start(tracks []media.Track, id string) (int, error) {
	bv, cid, err := splitID(id)
	if err != nil {
		return 0, err
	}
	if len(tracks) == 0 {
		return 0, ErrUnavailable
	}
	if cid == 0 {
		return 0, nil
	}
	want := media.ID(media.SourceBilibili, bv+"."+strconv.FormatInt(cid, 10))
	for i, t := range tracks {
		if t.ID == want {
			return i, nil
		}
	}
	return 0, ErrPartUnavailable
}

// Parts lists every playable page of a video in page order. It accepts a
// bare BV or a BV.CID and lists the pages either way: a CID names the page
// to start from, not the pages to list. A page whose CID repeats an earlier
// one appears once, and a page without a CID or page number is skipped.
func Parts(ctx context.Context, id string) ([]media.Track, error) {
	bv, _, err := splitID(id)
	if err != nil {
		return nil, err
	}
	return parts(ctx, bv)
}

func parts(ctx context.Context, bv string) ([]media.Track, error) {
	v, err := view(ctx, bv)
	if err != nil {
		return nil, err
	}
	tracks := make([]media.Track, 0, len(v.Pages))
	for _, part := range v.Pages {
		title := v.Title
		if len(v.Pages) > 1 {
			title = fmt.Sprintf("P%d %s · %s", part.Page, part.Part, v.Title)
		}
		t := track(bv+"."+strconv.FormatInt(part.CID, 10), title, v.Owner.Name, v.Pic, part.Duration, v.Stat.View)
		t.URL += "?p=" + strconv.Itoa(part.Page)
		tracks = append(tracks, t)
	}
	return tracks, nil
}

func Lookup(ctx context.Context, id string) (media.Track, error) {
	bv, cid, err := splitID(id)
	if err != nil {
		return media.Track{}, err
	}
	tracks, err := parts(ctx, bv)
	if err != nil {
		return media.Track{}, err
	}
	for _, t := range tracks {
		if cid == 0 || t.ID == media.ID(media.SourceBilibili, id) {
			t.ID = media.ID(media.SourceBilibili, id)
			return t, nil
		}
	}
	return media.Track{}, ErrUnavailable
}
