package main

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/vanillaiice/snaparser/v2/db"
)

// history is a section browsing messages by conversation: Chats or Snap history.
// Its state lasts as long as the archive, across switches of the section.
type history struct {
	app     *app
	archive *archive
	other   *history
	section int
	snaps   bool
	noun    string

	sel    *ui.Signal[selection]
	chosen *ui.Signal[int64] // the conversation chosen in the sidebar
	query  *ui.Signal[string]
	feed   *feed // the one shown
}

func newHistory(a *app, archive *archive, section int, noun string) *history {
	return &history{
		app: a, archive: archive, section: section, snaps: section == sectionSnaps, noun: noun,
		sel: ui.NewSignal(selection{}), chosen: ui.NewSignal(int64(0)), query: ui.NewSignal(""),
	}
}

func (h *history) conversations() []db.Conversation {
	if h.snaps {
		return h.archive.snapConversations
	}

	return h.archive.conversations
}

func (h *history) find(id int64) (db.Conversation, bool) {
	for _, c := range h.conversations() {
		if c.ID == id {
			return c, true
		}
	}

	return db.Conversation{}, false
}

func (h *history) count(c db.Conversation) int64 {
	if h.snaps {
		return c.SnapCount
	}

	return c.ChatCount
}

// open shows a conversation at its latest message, from any section.
func (h *history) open(conversation int64) {
	h.sel.Set(selection{conversation: conversation})
	h.chosen.Set(conversation)
	h.query.Set("")
	h.app.section.Set(h.section)
}

// openAt shows a message found by a search in its conversation.
func (h *history) openAt(m *message) {
	h.sel.Set(selection{conversation: m.conversation, target: m.id})
	h.chosen.Set(m.conversation)
	h.query.Set("")
}

func (h *history) search(query string) {
	if now := h.sel.Peek(); now.query != query {
		h.sel.Set(selection{conversation: now.conversation, query: query})
	}
}

func (h *history) view() {
	ui.Watch(h.chosen.Get, func(id, _ int64) {
		if now := h.sel.Peek(); now.conversation != id {
			h.sel.Set(selection{conversation: id, query: now.query})
		}
	})

	searchBar(h.query, func() string {
		if h.chosen.Get() != 0 {
			return "Search this conversation"
		}

		return "Search " + h.noun + " or senders"
	}, h.search, nil)

	ui.Row().Style(panel).Children(func() {
		h.sidebar()

		ui.Column().Style(feedPane).Selectable().Children(func() {
			ui.Dynamic(func() {
				sel := h.sel.Get()

				ui.Untrack(func() struct{} {
					h.feed = newFeed(h.archive, h.snaps, sel)
					h.feedView(h.feed)

					return struct{}{}
				})
			})
		})
	})
}

// searchBar runs search as typing pauses, and at once on Enter. extra adds
// controls after the field.
func searchBar(query *ui.Signal[string], placeholder func() string, search func(string), extra func()) {
	c := ui.Current()
	cancel := func() {}

	ui.OnCleanup(func() { cancel() })

	ui.Watch(func() string { return strings.TrimSpace(query.Get()) }, func(text, _ string) {
		cancel()

		cancel = c.After(250*time.Millisecond, func() { search(text) })
	})

	ui.Row().Style(searchBox).Children(func() {
		ui.Icon(searchIcon).Style(s.Width(18), s.Height(18), s.TextColor(muted))

		input := ui.TextInput(query).Search().Placeholder(placeholder).
			MaxLength(500).OnSubmit(func() { search(strings.TrimSpace(query.Peek())) })
		input.Label(placeholder).Style(searchInput).FocusRing(false)

		ui.Shortcut(ui.Cmd, ui.KeyF, func() { input.Focus() })

		ui.Show(func() bool { return query.Get() != "" }, func() {
			ui.Text("Clear").Style(textLink).OnClick(func() { query.Set("") })
		})

		if extra != nil {
			extra()
		}
	})
}

func (h *history) sidebar() {
	conversations := append([]db.Conversation{{Key: "All conversations"}}, h.conversations()...)

	var list *ui.ListElement[db.Conversation, int64]

	ui.Column().Style(sidebar).Children(func() {
		ui.Text("Conversations").Style(paneHeading)

		list = ui.List(conversations, func(c db.Conversation) int64 { return c.ID }, func(c db.Conversation, _ ui.ListRow) {
			if c.ID == 0 {
				ui.Text(c.Key).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.Padding(3, 0))

				return
			}

			ui.Row().Style(s.Gap(12)).Children(func() {
				ui.Text(c.Key).Style(s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true), s.Grow(1))
				ui.Text(number(h.count(c))).Style(badge)
			})
			ui.Text(date(c.LastActivityMicroseconds)).Style(small)
		}).Select(h.chosen).SelectionColor(yellow).SelectionTextColor(text).
			RowLabel(func(c db.Conversation) string { return c.Key }).
			RowStyle(s.Of(s.Padding(11, 12), s.Gap(6), s.Radius(9))).
			Label("Conversations").Style(s.Grow(1), s.MinHeight(0), s.Margin(0, 9, 9, 9))
	})

	// Opening a conversation from elsewhere brings it into view here.
	ui.Watch(h.chosen.Get, func(id, _ int64) {
		if i := slices.IndexFunc(conversations, func(c db.Conversation) bool { return c.ID == id }); i >= 0 {
			list.ScrollTo(i, 0)
		}
	})
}

func (h *history) feedView(f *feed) {
	ui.Row().Style(feedHeading).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
			title, detail := "All conversations", ""

			if f.sel.conversation != 0 {
				title, detail = h.archive.names[f.sel.conversation], "0 "+h.noun

				if c, ok := h.find(f.sel.conversation); ok {
					detail = number(h.count(c)) + " " + h.noun
				}
			}

			if f.searching() {
				detail = "Search: " + f.sel.query
			}

			if h.archive.mediaProblem != "" {
				detail = strings.TrimPrefix(detail+" · "+h.archive.mediaProblem, " · ")
			}

			ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.LetterSpacing(-0.25))

			ui.Row().Style(s.Gap(10)).Children(func() {
				if detail != "" {
					ui.Text(detail).Style(s.FontSize(12), s.TextColor(muted))
				}

				// The same conversation's other history.
				if c, ok := h.other.find(f.sel.conversation); ok && h.other.count(c) > 0 && !f.searching() {
					ui.Text("Show " + h.other.noun).Style(textLink).OnClick(func() { h.other.open(c.ID) })
				}
			})
		})

		order := "Oldest to newest · UTC"

		if f.searching() {
			order = "Best match · UTC"
		}

		ui.Text(order).Style(small, s.NoWrap(true))
	})

	ui.Show(func() bool { return f.problem.Get() != "" }, func() {
		ui.Text(f.problem).Style(s.Padding(12, 28), s.TextColor(s.Palette.Danger))
	})

	ui.Show(f.ready, func() {
		ui.Show(func() bool { return len(f.entries.Get()) == 0 }, func() {
			ui.Column().Style(s.Grow(1), s.Padding(48, 28), s.Gap(10)).Children(func() {
				ui.Text("No "+h.noun).Style(s.FontSize(16), s.FontWeight(s.Semibold))

				if f.searching() {
					ui.Text("Try another search or clear the current search.").Style(s.FontSize(13), s.TextColor(muted))
				}
			})
		}, func() { h.messageList(f) })
	}, func() {
		ui.Spacer()
	})
}

func (h *history) messageList(f *feed) {
	list := ui.List(f.entries, entry.key, func(e entry, _ ui.ListRow) {
		switch e.kind {
		case topEntry:
			f.topRow(h.noun)

		case dayEntry:
			ui.Row().Style(s.Justify(s.Center), s.Padding(14, 0, 10, 0)).Children(func() {
				ui.Text(e.day).Style(dayPill)
			})

		default:
			if e.message == f.trigger {
				f.c.Post(f.loadOlder)
			}

			h.messageRow(f, e.message)
		}
	}).EstimatedRowHeight(80).Header(func(e entry) bool { return e.kind == dayEntry }).
		NearEnd(10).EndReached(func(int) {
		if f.searching() {
			f.loadOlder()
		} else {
			f.loadNewer()
		}
	}).Label(h.noun)

	list.Style(s.Grow(1), s.MinHeight(0))

	f.list = list

	switch {
	case f.sel.target != 0:
		for i, e := range f.entries.Peek() {
			if e.id == f.sel.target && e.kind == messageEntry {
				list.ScrollTo(i, s.Center)
			}
		}

	case !f.searching():
		list.FollowEnd()
	}

	ui.Row().Style(feedFooter).Children(func() {
		if f.searching() {
			ui.Text(func() string {
				n := number(int64(len(f.entries.Get())))

				if f.hasOlder {
					n += "+"
				}

				return n + " matches"
			}).Style(s.FontSize(12), s.TextColor(muted))

			return
		}

		ui.Button("Latest " + h.noun + " ↓").Style(plainButton).
			Disabled(func() bool { return list.AtEnd() && !f.hasNewer.Get() }).
			OnClick(func() {
				if f.hasNewer.Peek() {
					// The latest messages are not loaded: open the conversation anew.
					h.sel.Set(selection{conversation: f.sel.conversation})

					return
				}

				list.ScrollToEnd()
			})
	})
}

// topRow heads the messages loaded. Showing it asks for older ones, in case the
// user got here before the page the messages below it asked for.
func (f *feed) topRow(noun string) {
	label := "No older " + noun

	if f.hasOlder {
		label = "Loading older " + noun + "…"

		f.c.Post(f.loadOlder)
	}

	ui.Row().Style(s.Justify(s.Center), s.Padding(14, 0, 4, 0)).Children(func() {
		ui.Text(label).Style(small)
	})
}

func (h *history) messageRow(f *feed, m *message) {
	side, look := s.Start, incoming

	if m.outgoing {
		side, look = s.End, outgoing
	}

	ui.Column().Style(s.Align(side), s.Padding(6.5, 28)).Children(func() {
		ui.Column().Style(s.Align(side), s.Width(s.Fill), s.MaxWidth(640), s.Gap(5)).Children(func() {
			ui.Row().Style(s.Gap(9), s.Padding(0, 3), s.FontSize(11)).Children(func() {
				from := ui.Text(m.from).Style(s.FontWeight(s.Semibold))

				if m.outgoing {
					from.Style(s.TextColor(accent))
				}

				when := m.clock

				if f.searching() {
					when = m.day + " " + m.clock
				}

				ui.Text(when).Style(small, s.FontFeatures("tnum"))

				if m.saved {
					ui.Row().Style(s.Gap(3), s.Padding(0, 5), s.Radius(4), s.Background(yellow), s.FontSize(10)).Children(func() {
						ui.Icon(bookmarkIcon).Style(s.Width(10), s.Height(10))
						ui.Text("Saved")
					})
				}
			})

			bubble := ui.Column().Style(look, s.Gap(8))

			if m.id == f.highlight {
				bubble.Style(s.Shadow(s.BoxShadow{Spread: 3, Color: background}, s.BoxShadow{Spread: 6, Color: accent}))
			}

			bubble.Children(func() {
				if m.text != "" {
					ui.Text(m.text).Style(s.FontSize(14), s.LineHeight(1.65), s.MinWidth(0))
				}

				for _, item := range m.attachments {
					h.app.attachmentView(item)
				}

				if m.text == "" && len(m.attachments) == 0 {
					ui.Row().Style(s.Gap(8), s.FontSize(12), s.TextColor(muted)).Children(func() {
						ui.Icon(imageIcon).Style(s.Width(15), s.Height(15))
						ui.Text(m.mediaType)
						ui.Text(m.note).Style(s.FontSize(11))
					})
				}
			})

			if f.searching() {
				ui.Text("View in conversation →").Style(textLink, s.Padding(2, 3)).OnClick(func() { h.openAt(m) })
			}

			if f.sel.conversation == 0 && m.title != m.from {
				ui.Text(m.title).Style(s.FontSize(10), s.TextColor(muted), s.Padding(0, 3))
			}
		})
	})
}
