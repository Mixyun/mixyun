package player

import (
	"context"
	"errors"
	"slices"
)

// The queue's entries by their UIDs, as another computer names them
// (remote control, #353): what it saw a moment ago may have moved since,
// so an index would name another entry. Those that name no entry of the
// queue change nothing.

// PlayEntry plays the entry uid from its start, as one the user chose, as
// PlayAt does.
func (p *Player) PlayEntry(uid string) {
	p.do(func() {
		if i := p.indexOf(uid); i >= 0 {
			p.choose(i)
			p.userFocus()
			p.playAt(i, 0, true)
		}
	})
}

// PlayEntryWhen plays the entry entryUID from its start, as PlayEntry does,
// when the queue's current entry is still currentUID: a play asked since,
// as remote control asks, makes a check's late answer stale.
func (p *Player) PlayEntryWhen(currentUID, entryUID string) {
	p.whenCurrent(currentUID, func() {
		if i := p.indexOf(entryUID); i >= 0 {
			p.choose(i)
			p.userFocus()
			p.playAt(i, 0, true)
		}
	})
}

// RemoveEntry takes the entry uid out of the queue, when it comes after
// the current one.
func (p *Player) RemoveEntry(uid string) {
	p.do(func() { p.editUpcoming(uid, "") })
}

// MoveEntry moves one upcoming entry to the position of another.
func (p *Player) MoveEntry(uid, to string) {
	if to != "" {
		p.do(func() { p.editUpcoming(uid, to) })
	}
}

// EditUpcoming checks both entry identities on the player goroutine. An empty
// destination removes the entry. A stale request leaves the queue intact.
func (p *Player) EditUpcoming(ctx context.Context, uid, to string) error {
	result := make(chan error, 1)
	p.do(func() {
		if err := ctx.Err(); err != nil {
			result <- err
			return
		}
		result <- p.editUpcoming(uid, to)
	})
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-p.done:
		return context.Canceled
	}
}

func (p *Player) editUpcoming(uid, to string) error {
	from := p.indexOf(uid)
	if from <= p.s.Index || from < 0 {
		return errors.New("entry is no longer upcoming")
	}
	at := -1
	if to != "" {
		at = p.indexOf(to)
		if at <= p.s.Index || at < 0 {
			return errors.New("destination is no longer upcoming")
		}
		if at == from {
			return nil
		}
	}
	moved := p.s.Queue[from]
	q := slices.Delete(slices.Clone(p.s.Queue), from, from+1)
	if at >= 0 {
		q = slices.Insert(q, at, moved)
	}
	p.s.Queue = q
	if at < 0 {
		p.syncRoaming()
	}
	p.emit(QueueChange)
	return nil
}
