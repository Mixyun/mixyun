package bilibili

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Audio struct {
	URL       string
	Codec     string
	Bandwidth int
	Duration  time.Duration
	Expires   time.Time
}

type representation struct {
	BaseURL   string
	BackupURL []string
	Alternate string   `json:"base_url"`
	Backups   []string `json:"backup_url"`
	Codecs    string
	Bandwidth int
}

func (r representation) address() string {
	for _, raw := range slices.Concat([]string{r.BaseURL, r.Alternate}, r.BackupURL, r.Backups) {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.User != nil {
			continue
		}
		host := u.Hostname()
		if strings.HasSuffix(host, ".bilivideo.com") || strings.HasSuffix(host, ".bilivideo.cn") || strings.HasSuffix(host, ".mountaintoys.cn") {
			return raw
		}
	}
	return ""
}

func Resolve(ctx context.Context, id string, saver bool) (Audio, error) {
	bv, cid, err := splitID(id)
	if err != nil {
		return Audio{}, err
	}
	if cid == 0 {
		v, err := view(ctx, bv)
		if err != nil {
			return Audio{}, err
		}
		cid = v.Pages[0].CID
	}
	var data struct {
		Timelength int64
		Dash       struct{ Audio []representation }
	}
	params := url.Values{"bvid": {bv}, "cid": {strconv.FormatInt(cid, 10)}, "fnval": {"16"}}
	if err := get(ctx, "player/playurl", params, &data); err != nil {
		return Audio{}, err
	}
	return selectAudio(data.Dash.Audio, data.Timelength, saver)
}

func selectAudio(reps []representation, ms int64, saver bool) (Audio, error) {
	var chosen Audio
	for _, r := range reps {
		if r.Codecs != "mp4a.40.2" || r.Bandwidth <= 0 {
			continue
		}
		if chosen.URL != "" && ((saver && r.Bandwidth >= chosen.Bandwidth) || (!saver && r.Bandwidth <= chosen.Bandwidth)) {
			continue
		}
		if raw := r.address(); raw != "" {
			chosen = Audio{URL: raw, Codec: r.Codecs, Bandwidth: r.Bandwidth, Duration: time.Duration(ms) * time.Millisecond}
		}
	}
	if chosen.URL == "" {
		return Audio{}, ErrUnavailable
	}
	u, _ := url.Parse(chosen.URL)
	if deadline, err := strconv.ParseInt(u.Query().Get("deadline"), 10, 64); err == nil {
		chosen.Expires = time.Unix(deadline, 0)
	}
	return chosen, nil
}
