// Package bilibili reads public video search results and DASH audio tracks.
package bilibili

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

const site = "https://www.bilibili.com/"

var videoID = regexp.MustCompile(`^BV[0-9A-Za-z]{10}$`)
var highlight = regexp.MustCompile(`</?em(?: class="keyword")?>`)
var ErrUnavailable = errors.New("Bilibili: no playable audio available")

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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.bilibili.com/x/"+path+"?"+values.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mixyun/0.9.1")
	if bv := values.Get("bvid"); bv != "" {
		req.Header.Set("Referer", site+"video/"+bv+"/")
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("Bilibili %s: HTTP %d", path, res.StatusCode)
	}
	var envelope struct {
		Code *int
		Data json.RawMessage
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&envelope); err != nil {
		return err
	}
	if envelope.Code == nil {
		return errors.New("Bilibili: invalid response")
	}
	if *envelope.Code != 0 {
		return fmt.Errorf("Bilibili: API error %d", *envelope.Code)
	}
	if len(envelope.Data) == 0 || string(envelope.Data) == "null" {
		return ErrUnavailable
	}
	return json.Unmarshal(envelope.Data, out)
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
	if strings.HasPrefix(pic, "//") {
		pic = "https:" + pic
	}
	if u, err := url.Parse(pic); err == nil && strings.HasSuffix(u.Hostname(), ".hdslb.com") && (u.Scheme == "http" || u.Scheme == "https") {
		u.Scheme = "https"
		t.Artwork = []media.Image{{URL: u.String(), Width: 640, Height: 400}}
	}
	return t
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
	err := get(ctx, "web-interface/view", url.Values{"bvid": {bv}}, &v)
	if err == nil && (v.BVID != bv || len(v.Pages) == 0 || v.Pages[0].CID <= 0) {
		err = ErrUnavailable
	}
	return v, err
}

func parts(ctx context.Context, bv string) ([]media.Track, error) {
	v, err := view(ctx, bv)
	if err != nil {
		return nil, err
	}
	var tracks []media.Track
	for _, part := range v.Pages {
		if part.CID <= 0 {
			continue
		}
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
