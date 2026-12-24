package main

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/vanillaiice/snaparser/v2/db"
)

const recordPageSize = 100

// records is a searchable, filtered table that loads by page as it scrolls.
type records[T any] struct {
	title, detail string
	filters       []string // "" means all
	allLabel      string
	columns       []ui.TableColumn
	key           func(T) int64
	cell          func(item T, column int)
	fetch         func(ctx context.Context, query, filter string, page db.Pagination) ([]T, error)
}

type recordQuery struct{ text, filter string }

func (r records[T]) view() {
	query, filter := ui.NewSignal(""), ui.NewSignal("")
	searched := ui.NewSignal("")

	searchBar(query, func() string { return "Search " + strings.ToLower(r.title) }, searched.Set, func() {
		ui.SelectNamed(filter, r.filters, func(v string) string {
			if v == "" {
				return r.allLabel
			}

			return label(v)
		}).Label("Filter").Style(plainButton, s.Width(180))
	})

	ui.Column().Style(panel).Selectable().Children(func() {
		ui.Column().Style(feedHeading, s.Gap(5), s.Justify(s.Center)).Children(func() {
			ui.Text(r.title).Style(s.FontSize(16), s.FontWeight(s.Semibold))

			if r.detail != "" {
				ui.Text(r.detail).Style(s.FontSize(12), s.TextColor(muted))
			}
		})

		ui.Dynamic(func() {
			q := recordQuery{searched.Get(), filter.Get()}

			ui.Untrack(func() struct{} {
				r.table(q)

				return struct{}{}
			})
		})
	})
}

func (r records[T]) table(q recordQuery) {
	c := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())

	ui.OnCleanup(cancel)

	items := ui.NewSignalFunc[[]T](nil, nil)
	ready, more, problem := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal("")
	loading := false

	load := func() {
		if loading {
			return
		}

		loading = true

		offset := len(items.Peek())

		go func() {
			page, err := r.fetch(ctx, q.text, q.filter, db.Pagination{Limit: recordPageSize + 1, Offset: offset})

			c.Post(func() {
				if ctx.Err() != nil {
					return
				}

				loading = false

				if err != nil {
					problem.Set("Could not load " + strings.ToLower(r.title) + ": " + err.Error())
				} else {
					problem.Set("")
					more.Set(len(page) > recordPageSize)

					known := items.Peek()
					items.Set(append(known[:len(known):len(known)], page[:min(len(page), recordPageSize)]...))
				}

				ready.Set(true)
			})
		}()
	}

	load()

	ui.Show(func() bool { return problem.Get() != "" }, func() {
		ui.Text(problem).Style(s.Padding(12, 28), s.TextColor(s.Palette.Danger))
	})

	ui.Show(func() bool { return ready.Get() && len(items.Get()) == 0 }, func() {
		ui.Column().Style(s.Grow(1), s.Padding(48, 28), s.Gap(10)).Children(func() {
			ui.Text("No "+strings.ToLower(r.title)).Style(s.FontSize(16), s.FontWeight(s.Semibold))

			if q != (recordQuery{}) {
				ui.Text("Try another search or filter.").Style(s.FontSize(13), s.TextColor(muted))
			}
		})
	}, func() {
		table := ui.Table(items, r.key, r.columns, r.cell).RowHeight(44).HeaderCell(blueHeader).Label(r.title)

		table.Style(s.Grow(1), s.MinHeight(0), s.FontSize(13))
		table.Rows.NearEnd(20).EndReached(func(int) {
			if more.Peek() {
				load()
			}
		})
	})

	ui.Row().Style(feedFooter).Children(func() {
		ui.Text(func() string {
			n := number(int64(len(items.Get())))

			if more.Get() {
				n += "+"
			}

			return n + " records"
		}).Style(s.FontSize(12), s.TextColor(muted))
	})
}

func blueHeader(cell ui.Element, _ int) { cell.Style(s.Background(blue), s.TextColor(text)) }

func plainCell(value string) {
	// Each cell is selectable by itself: an area's selection leaves out table rows.
	ui.Text(value).Style(s.SingleLine(true)).TooltipTruncated().Selectable()
}

func (a *app) friendsView(archive *archive) {
	records[db.Friend]{
		title: "Friends", allLabel: "All categories",
		filters: []string{"", "friends", "requests_sent", "blocked", "deleted", "hidden_suggestions", "ignored", "pending"},
		columns: []ui.TableColumn{
			{Title: "Username", MinWidth: 160}, {Title: "Display name", MinWidth: 140}, {Title: "Category", Width: 150},
			{Title: "Created", Width: 190}, {Title: "Modified", Width: 190}, {Title: "Source", MinWidth: 120},
		},
		key: func(f db.Friend) int64 { return f.ID },
		cell: func(f db.Friend, column int) {
			value := []string{f.Username, f.DisplayName, label(f.Category), f.CreationTimestamp, f.LastModifiedTimestamp, f.Source}[column]

			switch {
			case column < 2 && f.ConversationID != 0 && value != "":
				ui.Text(value).Style(textLink, s.FontSize(13), s.SingleLine(true)).OnClick(func() { a.chats.open(f.ConversationID) })

			case column == 0:
				ui.Column().Style(s.MinWidth(0)).Children(func() {
					plainCell(value)
					ui.Text("No chat history").Style(s.FontSize(10), s.TextColor(muted))
				})

			default:
				plainCell(value)
			}
		},
		fetch: func(ctx context.Context, query, filter string, page db.Pagination) ([]db.Friend, error) {
			return archive.store.ListFriends(ctx, db.FriendOptions{Pagination: page, Category: filter, Query: searchQuery(query)})
		},
	}.view()
}

func callsView(archive *archive) {
	records[db.Call]{
		title: "Calls", detail: "Incoming and outgoing calls, with exported dates and durations in seconds.",
		allLabel: "All directions", filters: []string{"", "incoming", "outgoing"},
		columns: []ui.TableColumn{
			{Title: "Date", Width: 190}, {Title: "Direction", Width: 100}, {Title: "Type", Width: 90},
			{Title: "Result", MinWidth: 110}, {Title: "People", Width: 80, Align: s.End}, {Title: "Seconds", Width: 90, Align: s.End},
			{Title: "City", MinWidth: 110}, {Title: "Country", MinWidth: 90}, {Title: "Network", MinWidth: 100},
		},
		key: func(c db.Call) int64 { return c.ID },
		cell: func(c db.Call, column int) {
			plainCell([]string{
				c.DateTime, label(c.Direction), c.Type, c.Result, fmt.Sprint(c.PeopleInChat),
				fmt.Sprint(c.Length), c.City, c.Country, c.Network,
			}[column])
		},
		fetch: func(ctx context.Context, query, filter string, page db.Pagination) ([]db.Call, error) {
			return archive.store.ListCalls(ctx, db.CallOptions{Pagination: page, Direction: filter, Query: query})
		},
	}.view()
}

var labels = map[string]string{
	"friends": "Friends", "requests_sent": "Requests sent", "blocked": "Blocked",
	"deleted": "Deleted", "hidden_suggestions": "Hidden suggestions", "ignored": "Ignored", "pending": "Pending requests",
	"incoming": "Incoming", "outgoing": "Outgoing", "display_name": "Display name changed",
	"email": "Email changed", "mobile_number": "Mobile number changed", "password": "Password changed",
	"bitmoji_linked": "Bitmoji linked", "data_report": "Data report requested",
}

func label(value string) string { return first(labels[value], value) }
