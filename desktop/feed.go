package main

import (
	"context"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// selection says what the message pane shows. target, if set, is a message to
// open the conversation at.
type selection struct {
	conversation int64
	query        string
	target       int64
}

type entryKind uint8

const (
	messageEntry entryKind = iota
	dayEntry
	topEntry
)

// entry is a row of the message list.
type entry struct {
	kind    entryKind
	id      int64
	message *message
	day     string
}

type entryKey struct {
	kind entryKind
	id   int64
}

func (e entry) key() entryKey { return entryKey{e.kind, e.id} }

// feed is a window of consecutive messages that grows at both ends as the user
// scrolls. Its fields belong to the main thread; pages load on goroutines.
type feed struct {
	archive *archive
	snaps   bool
	sel     selection
	c       *ui.Context
	ctx     context.Context

	// messages are in the order shown: oldest first, or best match first.
	messages []*message
	entries  *ui.Signal[[]entry]
	list     *ui.ListElement[entry, entryKey]

	newest, oldest int // offsets, newest first, of the window [newest, oldest)
	hasOlder       bool
	loading        bool
	trigger        *message // loads older messages once its row is made

	ready     *ui.Signal[bool]
	hasNewer  *ui.Signal[bool]
	problem   *ui.Signal[string]
	highlight int64
}

func newFeed(a *archive, snaps bool, sel selection) *feed {
	ctx, cancel := context.WithCancel(context.Background())

	ui.OnCleanup(cancel)

	f := &feed{
		archive: a, snaps: snaps, sel: sel, c: ui.Current(), ctx: ctx, highlight: sel.target,
		entries: ui.NewSignalFunc[[]entry](nil, slices.Equal),
		ready:   ui.NewSignal(false), hasNewer: ui.NewSignal(false), problem: ui.NewSignal(""),
	}

	f.loadFirst()

	return f
}

func (f *feed) searching() bool { return f.sel.query != "" }

// load reads a page off the main thread, then runs done on it.
func (f *feed) load(offset func() (int, error), limit int, done func(page []*message, offset int, more bool)) {
	if f.loading {
		return
	}

	f.loading = true

	go func() {
		var page []*message

		var more bool

		at, err := offset()
		if err == nil {
			read := f.archive.messages

			if f.snaps {
				read = f.archive.snaps
			}

			page, more, err = read(f.ctx, f.sel.conversation, f.sel.query, at, limit)
		}

		f.c.Post(func() {
			if f.ctx.Err() != nil {
				return // The user moved on.
			}

			f.loading = false

			if err != nil {
				f.problem.Set("Could not load messages: " + err.Error())
			} else {
				f.problem.Set("")

				done(page, at, more)
			}

			f.ready.Set(true)
		})
	}()
}

func (f *feed) loadFirst() {
	start := func() (int, error) {
		if f.sel.target == 0 {
			return 0, nil
		}

		find := f.archive.store.GetChatPosition

		if f.snaps {
			find = f.archive.store.GetSnapPosition
		}

		position, err := find(f.ctx, f.sel.target)

		return max(0, position.Offset-pageSize/2), err
	}

	f.load(start, pageSize, func(page []*message, offset int, more bool) {
		f.newest, f.oldest, f.hasOlder = offset, offset+len(page), more
		f.messages = page

		if !f.searching() {
			slices.Reverse(f.messages)
		}

		f.hasNewer.Set(offset > 0)
		f.update()
	})
}

// loadOlder adds the page before the window: above it, or for a search the next
// matches below.
func (f *feed) loadOlder() {
	if !f.hasOlder {
		return
	}

	f.load(func() (int, error) { return f.oldest, nil }, pageSize, func(page []*message, offset int, more bool) {
		f.oldest, f.hasOlder = offset+len(page), more

		if f.searching() {
			f.messages = append(f.messages, page...)
			f.update()

			return
		}

		slices.Reverse(page)

		previous := f.messages
		f.messages = append(page, previous...)

		// The list keeps the row at its top in place. Rows heading the window
		// (its status and first day) do not stay, so then hold the first message.
		atTop := false

		if f.list != nil && f.list.Valid() {
			top, _ := f.list.Visible()
			atTop = top < 2
		}

		f.update()

		if atTop && len(previous) > 0 {
			want := previous[0]

			f.list.ScrollTo(slices.IndexFunc(f.entries.Peek(), func(e entry) bool { return e.message == want }), s.Start)
		}
	})
}

// loadNewer adds the page after a window opened in the middle of a conversation.
func (f *feed) loadNewer() {
	if f.newest == 0 {
		return
	}

	start := max(0, f.newest-pageSize)

	f.load(func() (int, error) { return start, nil }, f.newest-start, func(page []*message, offset int, _ bool) {
		slices.Reverse(page)

		f.newest = offset
		f.messages = append(f.messages, page...)

		f.hasNewer.Set(offset > 0)
		f.update()
	})
}

// update derives the rows from the messages loaded.
func (f *feed) update() {
	entries := make([]entry, 0, len(f.messages)+16)

	if !f.searching() && len(f.messages) > 0 {
		f.trigger = nil

		if f.hasOlder {
			f.trigger = f.messages[min(8, len(f.messages)-1)]
		}

		// A new key per page makes the row anew, so that it asks for the next
		// page if it still shows.
		entries = append(entries, entry{kind: topEntry, id: int64(f.oldest)})
	}

	day := ""

	for _, m := range f.messages {
		if !f.searching() && m.day != day {
			day = m.day
			entries = append(entries, entry{kind: dayEntry, id: m.id, day: day})
		}

		entries = append(entries, entry{kind: messageEntry, id: m.id, message: m})
	}

	f.entries.Set(entries)
}
