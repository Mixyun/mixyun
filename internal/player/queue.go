package player

import (
	"context"
	"maps"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
)

// The queue's slice is never changed in place: State shares it.

// PlayTracks replaces the queue with tracks, and plays the one at start,
// which the user chose: though the queue would pass over it.
func (p *Player) PlayTracks(tracks []media.Track, start int) {
	tracks = slices.Clone(tracks)
	p.do(func() { p.playTracks(tracks, start) })
}

// PlayEndless plays tracks as PlayTracks does, from the first, and has
// more find what follows them where the queue runs out, in the radio's
// place, with autoplay on: a queue that goes on as it started, as Roam's.
// It does while the queue holds the last entry more gave it, so the
// queue cleared or replaced, the radio follows as ever; as it does once
// MixMusic started again, which keeps the queue alone.
func (p *Player) PlayEndless(tracks []media.Track, more func(context.Context) ([]media.Track, error)) {
	tracks = slices.Clone(tracks)
	p.do(func() {
		if p.playTracks(tracks, 0) {
			p.more, p.moreOf = more, p.s.Queue[len(p.s.Queue)-1].UID
			p.syncRoaming()
			p.prefetchEndless()
			p.emit(StateChange)
		}
	})
}

func (p *Player) syncRoaming() {
	if p.more != nil && p.indexOf(p.moreOf) >= 0 {
		p.s.Roaming = true
		return
	}
	if p.nextBatch != nil {
		p.nextBatch.cancel()
		p.nextBatch = nil
	}
	p.more, p.moreOf = nil, ""
	p.s.Roaming = false
}

// PlayWithRadio replaces the queue with t, which the user chose, and plays
// it at once. With autoplay on, t's radio follows it in the queue as soon
// as it is found, rather than once t ends; a queue replaced meanwhile gets
// none of it.
func (p *Player) PlayWithRadio(t media.Track) { p.do(func() { p.playWithRadio(t) }) }

// playWithRadio is PlayWithRadio on the player's goroutine.
func (p *Player) playWithRadio(t media.Track) {
	if p.refuses(t) {
		return
	}
	p.playTracks([]media.Track{t}, 0)
	if len(p.s.Queue) == 0 || !p.svc.Settings().Autoplay || spoken(t) || t.Source == media.SourceFile || t.Source == media.SourceNAS {
		return
	}
	seed := p.s.Queue[0]
	await(p, func(ctx context.Context) ([]media.Track, error) { return p.svc.Radio(ctx, t) }, func(found []media.Track, err error) {
		if err == nil && indexIn(p.s.Queue, seed.UID) >= 0 {
			p.addRadio(found, false)
		}
	})
}

// whenCurrent has play run on the player's goroutine when the queue's
// current entry is still uid, "" for none: a play asked since, as remote
// control or an assistant asks, makes a check's late answer stale, and the
// play it would run must not replace what was chosen.
func (p *Player) whenCurrent(uid string, play func()) {
	p.do(func() {
		if cur, ok := p.s.Current(); ok && cur.UID != uid || !ok && uid != "" {
			return
		}
		play()
	})
}

// PlayTracksWhen plays tracks from start, as PlayTracks does, when the
// queue's current entry is still uid.
func (p *Player) PlayTracksWhen(uid string, tracks []media.Track, start int) {
	tracks = slices.Clone(tracks)
	p.whenCurrent(uid, func() { p.playTracks(tracks, start) })
}

// PlayTracksOrdered replaces the queue with tracks in their own order, and
// plays the one at start, whichever order shuffle would make: a multi-part
// video plays its pages in order. The user's shuffle setting stays as it is.
func (p *Player) PlayTracksOrdered(tracks []media.Track, start int) {
	tracks = slices.Clone(tracks)
	p.do(func() { p.playTracksOrdered(tracks, start) })
}

// PlayTracksOrderedWhen plays tracks in order from start, as
// PlayTracksOrdered does, when the queue's current entry is still uid.
func (p *Player) PlayTracksOrderedWhen(uid string, tracks []media.Track, start int) {
	tracks = slices.Clone(tracks)
	p.whenCurrent(uid, func() { p.playTracksOrdered(tracks, start) })
}

// PlayWithRadioWhen plays t with its radio, as PlayWithRadio does, when the
// queue's current entry is still uid.
func (p *Player) PlayWithRadioWhen(uid string, t media.Track) {
	p.whenCurrent(uid, func() { p.playWithRadio(t) })
}

// PlayAll replaces the queue with tracks, and plays them from the first
// the queue doesn't pass over, as a collection's play button does;
// shuffled, from one of those at random, shuffle on. When it would pass
// over all of them, nothing changes, and the user is told why. One whose
// label of AI the app doesn't know yet is checked first.
func (p *Player) PlayAll(tracks []media.Track, shuffled bool) {
	tracks = slices.Clone(tracks)
	p.do(func() { p.playAll(tracks, shuffled) })
}

// playAllPrepared is a collection a play prepared: the entries made of its
// tracks once, the entry it starts at once the labels ahead are known, and
// what makes it stale.
type playAllPrepared struct {
	no       int
	items    []Item
	start    int
	shuffled bool
	uid      string
}

// PlayAllPrepare prepares the play of a collection, as PlayAll does, and
// tells ready once it knows the entry it starts at: the entries are made
// once, and the labels of those ahead that aren't known are asked while the
// settings skip those labeled as made with AI, so that the entry told of is
// the one that would play, not one a late answer passes over. ready runs
// outside the player's goroutine, with the preparation's number and that
// entry's index; the queue isn't changed, and PlayAllPlay plays the same
// preparation. A later preparation or another play makes this one stale;
// when every entry is passed over, that is told as PlayAll tells it, and
// ready isn't called.
func (p *Player) PlayAllPrepare(tracks []media.Track, shuffled bool, ready func(no, start int)) {
	tracks = slices.Clone(tracks)
	p.do(func() {
		if len(tracks) == 0 {
			return
		}
		p.prepSeq++
		prep := &playAllPrepared{no: p.prepSeq, items: p.items(tracks), shuffled: shuffled, uid: uidOf(p.s)}
		p.prep = prep
		p.prepareAllStart(prep, ready)
	})
}

// PlayAllPlay plays the collection a preparation prepared, starting at the
// entry it named, when that is still the player's latest preparation and
// the queue's current entry is still the one it prepared against: a play
// asked meanwhile, as remote control asks, wins. The entries are the ones
// prepared, made once.
func (p *Player) PlayAllPlay(no int) {
	p.do(func() {
		prep := p.prep
		if prep == nil || prep.no != no || uidOf(p.s) != prep.uid {
			return
		}
		p.prep = nil
		if prep.start < 0 || prep.start >= len(prep.items) || prep.items[prep.start].Skip != "" ||
			p.skipOf(prep.items[prep.start].Track) != "" {
			return
		}
		if prep.shuffled {
			p.s.Shuffle = true
		}
		p.playItems(prep.items, prep.start, false)
	})
}

// prepareAllStart selects the entry prep starts with: the first the queue
// doesn't pass over, or, shuffled, one of those at random, and then passes
// over the ones the labels of YouTube make it pass over. An entry it passes
// over is left out and the next candidate is tried: unshuffled, those after
// it in the collection's order; shuffled, the rest of the eligible entries
// in an order of its own, so that one passed over never hides the others.
func (p *Player) prepareAllStart(prep *playAllPrepared, ready func(int, int)) {
	var eligible []int
	for i, it := range prep.items {
		if it.Skip == "" {
			eligible = append(eligible, i)
		}
	}
	if len(eligible) == 0 {
		p.prep = nil
		p.notify(Notice{Message: allPassedOver(prep.items), Settings: true})
		return
	}
	if prep.shuffled {
		rand.Shuffle(len(eligible), func(i, j int) { eligible[i], eligible[j] = eligible[j], eligible[i] })
	}
	p.prepareAllAt(prep, eligible, 0, ready)
}

// prepareAllAt passes over the entries from candidates[pos] on that the
// labels YouTube answers make the queue pass over, asking those it doesn't
// know yet, and tells ready of the first left.
func (p *Player) prepareAllAt(prep *playAllPrepared, candidates []int, pos int, ready func(int, int)) {
	for ; pos < len(candidates); pos++ {
		i := candidates[pos]
		if i < 0 || i >= len(prep.items) {
			continue
		}
		it := prep.items[i]
		if it.Skip != "" {
			continue
		}
		if !p.checks(it.Track) {
			p.preparedAll(prep, i, ready)
			return
		}
		switch p.knownLabel(it.Track) {
		case LabelAI:
			p.markPrepared(prep, it.Track.ID)
			continue
		case LabelNone:
			p.preparedAll(prep, i, ready)
			return
		}
		labels, _ := p.labels()
		await(p, func(ctx context.Context) (Label, error) {
			ctx, cancel := context.WithTimeout(ctx, labelWait)
			defer cancel()
			return labels.Label(ctx, it.Track, true), nil
		}, func(label Label, _ error) {
			if p.prep != prep {
				return // another preparation or a play meanwhile
			}
			if label == LabelAI {
				p.markPrepared(prep, it.Track.ID)
				p.prepareAllAt(prep, candidates, pos+1, ready)
				return
			}
			p.preparedAll(prep, i, ready)
		})
		return
	}
	p.prep = nil
	p.notify(Notice{Message: allPassedOver(prep.items), Settings: true})
}

// prepHas reports whether the collection a play prepared holds the track
// id, whose eligibility, or whose passing over, a change of it could change.
func (p *Player) prepHas(id string) bool {
	if p.prep == nil {
		return false
	}
	for _, it := range p.prep.items {
		if it.Track.ID == id {
			return true
		}
	}
	return false
}

// preparedAll keeps prep's start and tells ready of it, outside the
// player's goroutine.
func (p *Player) preparedAll(prep *playAllPrepared, i int, ready func(int, int)) {
	prep.start = i
	go ready(prep.no, i)
}

// markPrepared has prep's entries of the track id passed over, as YouTube
// labels it: the labels learned are kept for the play of the preparation.
func (p *Player) markPrepared(prep *playAllPrepared, id string) {
	for i, it := range prep.items {
		if it.Track.ID == id && !it.Chosen && it.Skip == "" {
			prep.items[i].Skip = SkipMadeWithAI
		}
	}
}

// uidOf is the UID of the state's current entry, "" for none.
func uidOf(st State) string {
	if cur, ok := st.Current(); ok {
		return cur.UID
	}
	return ""
}

// playAllStart is what PlayAll starts with on the player's goroutine: the
// entries made of tracks, the index it starts at, and whether any isn't
// passed over.
func (p *Player) playAllStart(tracks []media.Track, shuffled bool) (items []Item, first int, open bool) {
	items = p.items(tracks)
	var eligible []int
	for i, it := range items {
		if it.Skip == "" {
			eligible = append(eligible, i)
		}
	}
	if len(eligible) == 0 {
		return items, -1, false
	}
	first = eligible[0]
	if shuffled {
		first = eligible[rand.IntN(len(eligible))]
	}
	return items, first, true
}

// playAll is PlayAll on the player's goroutine. It returns the entries it
// queued, none when it changed nothing.
func (p *Player) playAll(tracks []media.Track, shuffled bool) []Item {
	if len(tracks) == 0 {
		return nil
	}
	items, first, open := p.playAllStart(tracks, shuffled)
	if !open {
		p.notify(Notice{Message: allPassedOver(items), Settings: true})
		return nil
	}
	if shuffled {
		p.s.Shuffle = true
	}
	p.playItems(items, first, true)
	return items
}

// PlayNext puts tracks right after the current one. A track put there by
// itself is one the user chose, which plays though the queue would pass
// over it.
func (p *Player) PlayNext(tracks []media.Track) {
	tracks = slices.Clone(tracks)
	p.do(func() {
		items := p.chosenItems(tracks)
		if p.unshuffled != nil {
			// In the queue's own order too, they follow the current entry.
			at := 0
			if cur, ok := p.s.Current(); ok {
				at = indexIn(p.unshuffled, cur.UID) + 1
			}
			p.unshuffled = slices.Insert(slices.Clone(p.unshuffled), at, items...)
		}
		p.s.Queue = slices.Insert(slices.Clone(p.s.Queue), p.s.Index+1, items...)
		p.emit(QueueChange)
		if p.s.Index < 0 {
			if i := p.s.nextIndex(); i >= 0 {
				p.userFocus()
				p.playAt(i, 0, true)
			}
		}
	})
}

// Enqueue adds tracks at the end of the queue, before the tracks of the
// radio. A track added by itself is one the user chose, as for PlayNext.
func (p *Player) Enqueue(tracks []media.Track) {
	tracks = slices.Clone(tracks)
	p.do(func() {
		items := p.chosenItems(tracks)
		if u := p.unshuffled; u != nil {
			// In the queue's own order too.
			cur, _ := p.s.Current()
			p.unshuffled = slices.Insert(slices.Clone(u), enqueueAt(u, indexIn(u, cur.UID)), items...)
		}
		q := p.s.Queue
		p.s.Queue = slices.Insert(slices.Clone(q), enqueueAt(q, p.s.Index), items...)
		p.emit(QueueChange)
	})
}

// enqueueAt is where tracks added to q go: at its end, before the entries
// of the radio after the one at cur.
func enqueueAt(q []Item, cur int) int {
	at := len(q)
	for at > cur+1 && q[at-1].Radio {
		at--
	}
	return at
}

// indexIn is the index in q of the entry uid, or -1.
func indexIn(q []Item, uid string) int {
	if uid == "" {
		return -1
	}
	return slices.IndexFunc(q, func(it Item) bool { return it.UID == uid })
}

// RemoveAt takes the entry at i out of the queue, but the current one.
func (p *Player) RemoveAt(i int) {
	p.do(func() {
		if i == p.s.Index || i < 0 || i >= len(p.s.Queue) {
			return
		}
		p.s.Queue = slices.Delete(slices.Clone(p.s.Queue), i, i+1)
		if i < p.s.Index {
			p.s.Index--
		}
		p.syncRoaming()
		p.emit(QueueChange)
	})
}

// Move moves the entry at from to to.
func (p *Player) Move(from, to int) {
	p.do(func() {
		q := p.s.Queue
		if from == to || from < 0 || from >= len(q) {
			return
		}
		cur, hasCur := p.s.Current()
		moved := q[from]
		q = slices.Delete(slices.Clone(q), from, from+1)
		q = slices.Insert(q, min(max(to, 0), len(q)), moved)
		p.s.Queue = q
		if hasCur {
			p.s.Index = p.indexOf(cur.UID)
		}
		p.emit(QueueChange)
	})
}

// ClearUpcoming empties the queue after the current track.
func (p *Player) ClearUpcoming() {
	p.do(func() {
		p.s.Queue = slices.Clone(p.s.Queue[:p.s.Index+1])
		p.syncRoaming()
		p.emit(QueueChange)
	})
}

// SetShuffle keeps the current track and what played before it, and
// shuffles the rest of the queue after it; off, it puts the queue back in
// its own order.
func (p *Player) SetShuffle(on bool) { p.do(func() { p.setShuffle(on) }) }

// ToggleShuffle shuffles or unshuffles.
func (p *Player) ToggleShuffle() { p.do(func() { p.setShuffle(!p.s.Shuffle) }) }

// CyclePlayMode combines the phone's shuffle and repeat control. Change both
// in the same player command so observers see only the resulting mode.
func (p *Player) CyclePlayMode() {
	p.do(func() {
		switch {
		case p.s.Shuffle:
			p.s.Repeat = RepeatAll
			p.setShuffle(false)
		case p.s.Repeat == RepeatOff:
			p.setShuffle(true)
		default:
			p.cycleRepeat()
		}
	})
}

// CycleRepeat repeats the queue, then the track, then nothing.
func (p *Player) CycleRepeat() { p.do(p.cycleRepeat) }

func (p *Player) cycleRepeat() {
	switch p.s.Repeat {
	case RepeatOff:
		p.s.Repeat = RepeatAll
	case RepeatAll:
		p.s.Repeat = RepeatOne
	default:
		p.s.Repeat = RepeatOff
	}
	p.report()
	p.emit(StateChange)
}

func (p *Player) items(tracks []media.Track) []Item {
	items := make([]Item, len(tracks))
	for i, t := range tracks {
		items[i] = p.item(t, false)
	}
	return items
}

// chosenItems are the entries of tracks the user queued: one queued by
// itself is chosen.
func (p *Player) chosenItems(tracks []media.Track) []Item {
	items := p.items(tracks)
	if len(items) == 1 {
		items[0].Chosen, items[0].Skip = true, p.keptSkip(items[0].Track)
	}
	return items
}

func (p *Player) playTracks(tracks []media.Track, start int) bool {
	if len(tracks) == 0 {
		return false
	}
	items := p.items(tracks)
	first := min(max(start, 0), len(items)-1)
	// The queue stays as it was when the settings hide the track chosen.
	if p.refuses(items[first].Track) {
		return false
	}
	items[first].Chosen, items[first].Skip = true, ""
	p.playItems(items, first, false)
	return true
}

// playTracksOrdered is PlayTracksOrdered on the player's goroutine.
func (p *Player) playTracksOrdered(tracks []media.Track, start int) bool {
	if len(tracks) == 0 {
		return false
	}
	items := p.items(tracks)
	first := min(max(start, 0), len(items)-1)
	if p.refuses(items[first].Track) {
		return false
	}
	items[first].Chosen, items[first].Skip = true, ""
	p.playItemsOrdered(items, first)
	return true
}

// playItemsOrdered replaces the queue with items in their order and plays
// the one at first, leaving shuffle as the user set it: the pages of a video
// keep their order though shuffle would mix them.
func (p *Player) playItemsOrdered(items []Item, first int) {
	p.userFocus()
	p.prep = nil
	p.unshuffled = nil
	p.setPlayed(nil)
	p.s.Queue, p.s.Index = items, -1
	p.syncRoaming()
	p.emit(QueueChange)
	p.playAt(first, 0, true)
}

// playItems replaces the queue with items, and plays the one at first, or,
// for a list played, the first from there that it doesn't pass over, once
// checked.
func (p *Player) playItems(items []Item, first int, list bool) {
	p.userFocus()
	p.prep = nil
	p.unshuffled = nil
	p.setPlayed(nil)
	if p.s.Shuffle {
		p.unshuffled = items
		items = p.shuffledFrom(items, first)
		first = 0
	}
	// Nothing of the new queue is current until it plays: the index of the
	// queue before would name one of its entries, which then wouldn't
	// become current, as an episode resumes as it does (#275).
	p.s.Queue, p.s.Index = items, -1
	p.syncRoaming()
	p.emit(QueueChange)
	if !list || !p.skipsAI() {
		p.playAt(first, 0, true)
		return
	}
	// What played stops, and nothing of the new queue is current, until its
	// first track to play is found.
	p.s.Index, p.s.Position, p.s.Duration = -1, 0, 0
	p.hold()
	p.step(&move{dir: 1, held: true}, first)
}

func (p *Player) setShuffle(on bool) {
	if on == p.s.Shuffle {
		return
	}
	cur, hasCur := p.s.Current()
	q := p.s.Queue
	if on {
		p.unshuffled = q
		p.s.Queue = p.shuffledFrom(q, p.s.Index)
	} else if p.unshuffled != nil {
		// The entries come back in their own order as the queue has them
		// now, chosen or passed over since they were shuffled.
		live := make(map[string]Item, len(q))
		for _, it := range q {
			live[it.UID] = it
		}
		order := make([]Item, 0, len(q))
		for _, it := range p.unshuffled {
			if l, ok := live[it.UID]; ok {
				order = append(order, l)
				delete(live, it.UID)
			}
		}
		for _, it := range q {
			if _, ok := live[it.UID]; ok {
				order = append(order, it)
			}
		}
		p.s.Queue = order
		p.unshuffled = nil
	}
	p.s.Shuffle = on
	if hasCur {
		p.s.Index = p.indexOf(cur.UID)
	}
	p.emit(QueueChange)
	p.report()
}

// shuffledFrom is q shuffled around its entry at, or -1: the entries
// before it that played stay before it, in their order, and the rest of q
// follows it in random order, the entries before it that haven't played
// included, as a list started in its middle leaves them. The user's own
// entries come first, then the radio's, so that what they add still goes
// before the radio's.
func (p *Player) shuffledFrom(q []Item, at int) []Item {
	out := make([]Item, 0, len(q))
	var own, radio []Item
	for i, it := range q {
		switch {
		case i == at:
		case i < at && p.played[it.UID]:
			out = append(out, it)
		case it.Radio:
			radio = append(radio, it)
		default:
			own = append(own, it)
		}
	}
	if at >= 0 && at < len(q) {
		out = append(out, q[at])
	}
	shuffle(own)
	shuffle(radio)
	out = append(out, own...)
	return append(out, radio...)
}

func shuffle(items []Item) {
	rand.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
}

// markPlayed notes that the entry uid became current. It replaces the
// marks rather than change them, as what is published shares them.
func (p *Player) markPlayed(uid string) {
	if p.played[uid] {
		return
	}
	played := maps.Clone(p.played)
	if played == nil {
		played = map[string]bool{}
	}
	played[uid] = true
	p.setPlayed(played)
}

// radioSeed is the entry the radio at the end of the queue starts from:
// the current one, or when the queue passes over it, as one the user just
// disliked, the last before it that it doesn't.
func (p *Player) radioSeed() (Item, bool) {
	for i := min(p.s.Index, len(p.s.Queue)-1); i >= 0; i-- {
		if p.s.Queue[i].Skip == "" {
			return p.s.Queue[i], true
		}
	}
	return Item{}, false
}

type endlessRevision interface {
	RoamRevision() uint64
}

func (p *Player) roamRevision() uint64 {
	if svc, ok := p.svc.(endlessRevision); ok {
		return svc.RoamRevision()
	}
	return 0
}

type endlessBatch struct {
	revision uint64
	tail     string
	cancel   context.CancelFunc
	ready    chan struct{}
	tracks   []media.Track
	err      error
}

// Start once with five entries left. The normal end-of-queue path consumes
// the result and still applies current queue exclusions and playback policy.
func (p *Player) prefetchEndless() {
	if p.more == nil || p.nextBatch != nil || len(p.s.Queue)-p.s.Index != 5 || !p.svc.Settings().Autoplay || p.s.Repeat != RepeatOff {
		return
	}
	ctx, cancel := context.WithCancel(p.ctx)
	batch := &endlessBatch{revision: p.roamRevision(), tail: p.moreOf, cancel: cancel, ready: make(chan struct{})}
	p.nextBatch = batch
	find := p.more
	go func() {
		defer close(batch.ready)
		defer cancel()
		batch.tracks, batch.err = find(ctx)
	}()
}

// extendWithRadio adds tracks like seed's to the queue, or more of an
// endless queue's (PlayEndless), and then tells whether it added any, or
// why it couldn't find them.
func (p *Player) extendWithRadio(seed Item, then func(added bool, err error)) {
	find := func(ctx context.Context) ([]media.Track, error) { return p.svc.Radio(ctx, seed.Track) }
	endless := p.more != nil && indexIn(p.s.Queue, p.moreOf) >= 0
	if endless {
		find = p.more
		if batch := p.nextBatch; batch != nil && (batch.tail != p.moreOf || batch.revision != p.roamRevision()) {
			batch.cancel()
			p.nextBatch = nil
		}
		if batch := p.nextBatch; batch != nil {
			more := p.more
			find = func(ctx context.Context) ([]media.Track, error) {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-batch.ready:
					if batch.err != nil {
						return more(ctx)
					}
					return batch.tracks, nil
				}
			}
		}
	}
	token := p.loadToken
	await(p, find, func(found []media.Track, err error) {
		if token != p.loadToken {
			then(false, context.Canceled)
			return
		}
		if endless && p.nextBatch != nil {
			p.nextBatch.cancel()
			p.nextBatch = nil
		}
		if err != nil {
			then(false, err)
			return
		}
		added, err := p.addRadio(found, endless)
		if added && endless {
			p.moreOf = p.s.Queue[len(p.s.Queue)-1].UID
		}
		p.syncRoaming()
		then(added, err)
	})
}

// addRadio adds, of the tracks a radio found, those it keeps at the end
// of the queue, as the radio's entries, and tells whether it added any,
// or that all it would have added YouTube labels as made with AI.
func (p *Player) addRadio(found []media.Track, endless bool) (added bool, err error) {
	queued := make([]media.Track, len(p.s.Queue))
	for i, it := range p.s.Queue {
		queued[i] = it.Track
	}
	key := SongKey
	if endless {
		var recordings match.Recordings
		key = recordings.Key
	}
	tracks, labeled := p.withoutLabeled(radioSelection(found, queued, key))
	tracks = tracks[:min(len(tracks), radioMax)]
	if len(tracks) == 0 {
		if labeled {
			return false, errOnlyLabeled
		}
		return false, nil
	}
	items := make([]Item, len(tracks))
	for i, t := range tracks {
		items[i] = p.item(t, true)
	}
	p.s.Queue = append(slices.Clone(p.s.Queue), items...)
	if p.unshuffled != nil {
		p.unshuffled = append(slices.Clone(p.unshuffled), items...)
	}
	p.emit(QueueChange)
	p.passing.radios++
	p.checkRadio(items)
	return true, nil
}

// uploadMark matches what marks an upload in a title, in brackets:
// official video, lyrics, audio and the like.
var uploadMark = regexp.MustCompile(`(?i)[(\[][^)\]]*\b(?:official|video|audio|lyrics?|visuali[sz]er|mv|hd|4k)\b[^)\]]*[)\]]`)

// SongKey names a song across its uploads and versions: its title without
// what marks an upload, and its first artist, in letters and digits.
func SongKey(t media.Track) string {
	artist := ""
	if len(t.Artists) > 0 {
		artist = t.Artists[0].Name
	}
	return plain(uploadMark.ReplaceAllString(t.Title, "")) + "|" + plain(artist)
}

// plain keeps the letters and digits of s, in lower case.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return r
		}
		return -1
	}, strings.ToLower(s))
}

// RadioTracks keeps, of what a radio suggests, the songs not queued yet:
// neither the same upload nor another of the same song. It leaves out the
// music videos, uploads and episodes a radio suggests beside its songs,
// and keeps them only when it has no song left to add, so that the music
// carries on.
func RadioTracks(found, queued []media.Track) []media.Track {
	return radioSelection(found, queued, SongKey)
}

func radioSelection(found, queued []media.Track, key func(media.Track) string) []media.Track {
	if songs := radioTracks(found, queued, false, key); len(songs) > 0 {
		return songs
	}
	return radioTracks(found, queued, true, key)
}

// radioTracks keeps, of what a radio suggests, the songs not queued yet,
// or the videos.
func radioTracks(found, queued []media.Track, videos bool, keyFor func(media.Track) string) []media.Track {
	ids := map[string]bool{}
	songs := map[string]bool{}
	for _, t := range queued {
		ids[t.ID] = true
		songs[keyFor(t)] = true
	}
	var out []media.Track
	for _, t := range found {
		if t.Video != videos {
			continue
		}
		key := keyFor(t)
		if ids[t.ID] || songs[key] {
			continue
		}
		ids[t.ID], songs[key] = true, true
		out = append(out, t)
	}
	return out
}
