package pluginsources

import (
	"context"
	"errors"
	"strings"

	"github.com/fzn0x/mixmusic/internal/media"
)

const MaxComments = 20

// Comment is read-only public text. No profile links, cookies or reply threads.
type Comment struct {
	ID     string `json:"id"`
	Author string `json:"author"`
	Text   string `json:"text"`
	TimeMs int64  `json:"timeMs,omitempty"`
	Likes  int64  `json:"likes,omitempty"`
}

type CommentPage struct {
	Items      []Comment `json:"items"`
	NextCursor string    `json:"nextCursor"`
}

type CommentsFunc func(ctx context.Context, id, cursor string) (CommentPage, error)

type Comments struct {
	Items    []Comment
	Next     func(context.Context) (Comments, error) `json:"-"`
	source   media.Source
	revision uint64
}

// Current rejects a response invalidated between delivery and display.
func (c Comments) Current(r *Registry) bool {
	_, rev, err := r.accountEntry(c.source)
	return err == nil && rev == c.revision
}

func (r *Registry) TrackComments(ctx context.Context, t media.Track) (Comments, error) {
	src, id, err := media.ParseID(t.ID)
	if err != nil || src != t.Source || !media.ValidPluginNative(id) {
		return Comments{}, media.ErrBadID
	}
	return r.comments(ctx, src, id, pageTrail{}, nil)
}

func (r *Registry) comments(ctx context.Context, src media.Source, id string, p pageTrail, seen map[string]bool) (_ Comments, err error) {
	entry, p, err := p.begin(ctx, r, src)
	if err != nil {
		return Comments{}, err
	}
	if entry.comments == nil {
		return Comments{}, errors.New("this source does not provide comments")
	}
	defer entry.measure.start(OpComments)(&err)
	raw, err := entry.comments(ctx, id, p.cursor())
	if err != nil {
		return Comments{}, err
	}
	if err := CheckCursor(raw.NextCursor); err != nil {
		return Comments{}, err
	}
	if raw.Items == nil {
		return Comments{}, errors.New("invalid comment page")
	}
	out := Comments{source: src, revision: p.revision}
	ids := make(map[string]bool, len(seen)+MaxComments)
	for k := range seen {
		ids[k] = true
	}
	for _, c := range raw.Items {
		if len(c.ID) > 256 || strings.TrimSpace(c.ID) == "" || ids[c.ID] || len(c.Text) > 8192 || len(c.Author) > 512 {
			continue
		}
		c.Text = commentText(c.Text)
		if c.Text == "" {
			continue
		}
		c.Author = strings.Join(strings.Fields(commentText(c.Author)), " ")
		if c.TimeMs < 0 || c.TimeMs > 253402300799999 {
			c.TimeMs = 0
		}
		c.Likes = max(0, c.Likes)
		ids[c.ID] = true
		out.Items = append(out.Items, c)
		if len(out.Items) == MaxComments {
			break
		}
	}
	if next, ok := p.advance(raw.NextCursor, maxSourcePages); ok && len(out.Items) > 0 {
		out.Next = func(ctx context.Context) (Comments, error) { return r.comments(ctx, src, id, next, ids) }
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if err := p.checkLocked(ctx, r, entry); err != nil {
		return Comments{}, err
	}
	return out, nil
}

func commentText(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < ' ' && r != '\n' && r != '\t' || r >= 0x7f && r <= 0x9f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return -1
		}
		return r
	}, s))
}
