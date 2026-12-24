package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/vanillaiice/snaparser/v2/db"
	"github.com/vanillaiice/snaparser/v2/parser"
)

const total = 400

// testApp shows an archive with one long conversation and one short one.
func testApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()

	history := make(parser.ChatHistory)
	start := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)

	add := func(key string, i int, content string) {
		at := start.Add(time.Duration(i) * 20 * time.Minute)

		history[key] = append(history[key], parser.Chat{
			From: key, MediaType: "TEXT", Content: &content, IsSender: i%3 == 0,
			Created: at.Format("2006-01-02 15:04:05 UTC"), CreatedMicrosecond: at.UnixMicro(),
		})
	}

	for i := range total {
		add("long", i, fmt.Sprintf("Message %04d", i))
	}

	add("short", 0, "Hello مرحبا 😂")
	add("short", 1, "https://example.com/"+strings.Repeat("longsegment", 30))

	export := t.TempDir()

	for i, file := range []struct{ name, mediaType string }{{"voice.mp4", "NOTE"}, {"program.exe", "MEDIA"}} {
		add("short", 2+i, "")

		chat := &history["short"][2+i]
		chat.MediaType, chat.MediaIDS = file.mediaType, strings.TrimSuffix(file.name, filepath.Ext(file.name))

		media := filepath.Join(export, "chat_media")

		if err := errors.Join(os.MkdirAll(media, 0700), os.WriteFile(filepath.Join(media, "2026-01-01_"+file.name), nil, 0600)); err != nil {
			t.Fatal(err)
		}
	}

	path := filepath.Join(t.TempDir(), "test.db")

	store, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := errors.Join(store.Import(context.Background(), parser.Backup{
		ChatHistory: &history, ExportDirectory: export,
		SnapHistory: &parser.SnapHistory{"short": {{From: "short", MediaType: "IMAGE", Created: "2026-01-02 08:00:00 UTC"}}},
		Friends:     &parser.Friends{Friends: []parser.Friend{{Username: "short", DisplayName: "Shorty"}}, BlockedUsers: []parser.Friend{{Username: "stranger"}}},
		TalkHistory: &parser.TalkHistory{IncomingCalls: calls(250), OutgoingCalls: []parser.Call{{DateTime: "2020", City: "Aswan"}}},
	}), store.Close()); err != nil {
		t.Fatal(err)
	}

	archive, err := openArchive(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}

	a := newApp(path, archive)
	tt := ui.NewTester(a.view, 1200, 800)

	t.Cleanup(func() {
		tt.Close()
		a.close()
	})

	waitFor(t, tt, "first page", func() bool { return a.chats.feed.ready.Peek() })

	return a, tt
}

func calls(n int) []parser.Call {
	items := make([]parser.Call, n)

	for i := range items {
		items[i] = parser.Call{DateTime: fmt.Sprintf("2026-%04d", i), City: "Cairo"}
	}

	return items
}

// waitFor draws frames until the database's goroutine delivered.
func waitFor(t *testing.T, tt *ui.Tester, what string, done func() bool) {
	t.Helper()

	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		tt.Frame()

		if done() {
			tt.Frame()

			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; shown: %q", what, tt.Texts())
		}
	}
}

func openLong(t *testing.T, a *app, tt *ui.Tester) { openConversation(t, a, tt, "long") }

func openConversation(t *testing.T, a *app, tt *ui.Tester, name string) {
	t.Helper()

	if err := tt.Click(name); err != nil {
		t.Fatal(err)
	}

	waitFor(t, tt, "the conversation", func() bool { return a.chats.feed.sel.conversation != 0 && a.chats.feed.ready.Peek() })
}

func numbers(f *feed) []string {
	var out []string

	for _, m := range f.messages {
		out = append(out, m.text)
	}

	return out
}

func TestOpensAtLatestWithoutLoadingEverything(t *testing.T) {
	a, tt := testApp(t)
	openLong(t, a, tt)

	for range 20 {
		tt.Frame()
		time.Sleep(time.Millisecond)
	}

	if !tt.HasExactText(fmt.Sprintf("Message %04d", total-1)) {
		t.Fatalf("latest message not shown: %q", tt.Texts())
	}

	if n := len(a.chats.feed.messages); n != pageSize {
		t.Fatalf("loaded %d messages before scrolling, want %d", n, pageSize)
	}

	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("signals read outside bindings at %v", u)
	}
}

func TestScrollingUpLoadsAllHistoryInPlace(t *testing.T) {
	a, tt := testApp(t)
	openLong(t, a, tt)

	middle := ui.Point{X: 700, Y: 450}

	for step := 0; len(a.chats.feed.messages) < total; step++ {
		if step > 2000 {
			t.Fatalf("stuck with %d messages", len(a.chats.feed.messages))
		}

		tt.Scroll(middle, 0, -300)
		tt.Frame()

		if a.chats.feed.loading {
			before := visible(a, tt)
			count := len(a.chats.feed.messages)

			waitFor(t, tt, "older messages", func() bool { return !a.chats.feed.loading })

			if len(a.chats.feed.messages) == count {
				t.Fatal("nothing was added")
			}

			// A row in view before the page came must be where it was. Rows at
			// the very top may shift by a day divider.
			after := visible(a, tt)
			kept := false

			for text, y := range before {
				if now, ok := after[text]; ok && now-y < 90 && y-now < 90 {
					kept = true
				}
			}

			if !kept {
				t.Fatalf("the view jumped: %v, then %v", before, after)
			}
		}
	}

	want := make([]string, total)

	for i := range want {
		want[i] = fmt.Sprintf("Message %04d", i)
	}

	if got := numbers(a.chats.feed); !slices.Equal(got, want) {
		t.Fatalf("messages out of order or repeated: %q", got)
	}
}

func visible(a *app, tt *ui.Tester) map[string]float32 {
	shown := make(map[string]float32)

	for _, m := range a.chats.feed.messages {
		if r, ok := tt.Find(m.text); ok && r.Y > 240 && r.Y < 740 {
			shown[m.text] = r.Y
		}
	}

	return shown
}

func TestSearchOpensMessageInConversation(t *testing.T) {
	a, tt := testApp(t)

	if err := tt.Click("Search messages or senders"); err != nil {
		t.Fatal(err)
	}

	tt.Type(`0100`)
	tt.Advance(300 * time.Millisecond)
	waitFor(t, tt, "results", func() bool { return a.chats.feed.searching() && a.chats.feed.ready.Peek() })

	if len(a.chats.feed.messages) != 1 || !tt.HasText("1 matches") {
		t.Fatalf("results %q, shown %q", numbers(a.chats.feed), tt.Texts())
	}

	if err := tt.Click("View in conversation →"); err != nil {
		t.Fatal(err)
	}

	waitFor(t, tt, "context", func() bool { return a.chats.feed.sel.target != 0 && a.chats.feed.ready.Peek() })
	tt.Advance(300 * time.Millisecond)

	if a.chats.feed.sel.target == 0 || a.chats.query.Peek() != "" {
		t.Fatalf("clearing the search left the context: %+v", a.chats.feed.sel)
	}

	for _, want := range []string{"Message 0099", "Message 0100", "Message 0101"} {
		if !tt.HasExactText(want) {
			t.Errorf("%s not shown around the result: %q", want, tt.Texts())
		}
	}

	// Newer history loads on the way down, without gaps.
	for step := 0; a.chats.feed.newest > 0; step++ {
		if step > 2000 {
			t.Fatalf("stuck %d messages from the end", a.chats.feed.newest)
		}

		tt.Scroll(ui.Point{X: 700, Y: 450}, 0, 300)
		waitFor(t, tt, "newer messages", func() bool { return !a.chats.feed.loading })
	}

	got := numbers(a.chats.feed)

	for i := 1; i < len(got); i++ {
		var previous, now int

		fmt.Sscanf(got[i-1]+" "+got[i], "Message %d Message %d", &previous, &now)

		if now != previous+1 {
			t.Fatalf("gap between %q and %q", got[i-1], got[i])
		}
	}

	if got[len(got)-1] != fmt.Sprintf("Message %04d", total-1) {
		t.Fatalf("ends at %q", got[len(got)-1])
	}
}

func TestSearchTreatsSyntaxLiterally(t *testing.T) {
	a, tt := testApp(t)

	click(t, tt, "Search messages or senders")
	tt.Type(`"AND ( NOT*`)
	tt.Advance(300 * time.Millisecond)
	waitFor(t, tt, "results", func() bool { return a.chats.feed.searching() && a.chats.feed.ready.Peek() })

	if p := a.chats.feed.problem.Peek(); p != "" || !tt.HasText("No messages") {
		t.Fatalf("problem %q, shown %q", p, tt.Texts())
	}
}

func TestMissingArchiveIsNotCreated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "none.db")

	if _, err := openArchive(context.Background(), path); !errors.Is(err, errNoArchive) {
		t.Fatalf("error %v", err)
	}

	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("looking for an archive created one: %v", err)
	}
}

func TestAttachmentKinds(t *testing.T) {
	for _, c := range []struct{ path, mediaType, want string }{
		{"a.JPG", "MEDIA", "image"}, {"a.mp4", "MEDIA", "video"}, {"a.mp4", "NOTE", "audio"},
		{"a.m4a", "NOTE", "audio"}, {"a.exe", "MEDIA", "file"}, {"a.md", "MEDIA", "file"},
	} {
		if got := attachmentKind(c.path, c.mediaType); got != c.want {
			t.Errorf("%s (%s) is %q, want %q", c.path, c.mediaType, got, c.want)
		}
	}
}

func TestAttachmentsOpenSafelyAndLongWordsFit(t *testing.T) {
	a, tt := testApp(t)

	opened, revealed := make(chan string, 1), make(chan string, 1)

	a.openFile = func(path string) error { opened <- filepath.Base(path); return nil }
	a.showFile = func(path string) error { revealed <- filepath.Base(path); return nil }

	tt.Resize(800, 800)
	openConversation(t, a, tt, "short")

	if r, ok := tt.Find("https://example.com/" + strings.Repeat("longsegment", 30)); !ok || r.X+r.W > 800-28 {
		t.Errorf("long word reaches %v (shown: %v) in a window 800 wide", r.X+r.W, ok)
	}

	for label, result := range map[string]chan string{"▶  Play voice note": opened, "Show file in folder": revealed} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}

		want := map[chan string]string{opened: "2026-01-01_voice.mp4", revealed: "2026-01-01_program.exe"}[result]

		select {
		case got := <-result:
			if got != want {
				t.Errorf("%s used %s, want %s", label, got, want)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("%s did nothing", label)
		}
	}
}

// copyDrag copies what a drag from the start of one text to the end of another
// selects.
func copyDrag(t *testing.T, tt *ui.Tester, from, to string) string {
	t.Helper()

	first, ok := tt.Find(from)
	last, found := tt.Find(to)

	if !ok || !found {
		t.Fatalf("%q or %q not shown: %q", from, to, tt.Texts())
	}

	tt.Drag(ui.Point{X: first.X + 1, Y: first.Y + 3}, ui.Point{X: last.X + last.W + 5, Y: last.Y + last.H - 3})
	tt.Key(ui.Cmd, ui.KeyC)

	// With some fonts the drag ends in the next, empty selection: a line break.
	return strings.TrimSpace(tt.Clipboard())
}

func TestCopiesText(t *testing.T) {
	a, tt := testApp(t)
	openConversation(t, a, tt, "short")

	const message = "Hello مرحبا 😂"

	if got := copyDrag(t, tt, message, message); !strings.Contains(got, "Hello") {
		t.Errorf("message copied as %q", got)
	}

	openLong(t, a, tt)

	if got := copyDrag(t, tt, "Message 0396", "Message 0398"); !strings.Contains(got, "Message 0396") || !strings.Contains(got, "Message 0397") {
		t.Errorf("messages copied as %q", got)
	}

	click(t, tt, "Calls")
	waitFor(t, tt, "calls", func() bool { return tt.HasText("2026-0249") })

	if got := copyDrag(t, tt, "2026-0249", "2026-0249"); got != "2026-0249" {
		t.Errorf("call copied as %q", got)
	}

	const help = "Open a different export, or rebuild this one. Either replaces the archive shown."

	click(t, tt, "Archive")

	if got := copyDrag(t, tt, help, help); got != help {
		t.Errorf("help copied as %q", got)
	}
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()

	if err := tt.Click(label); err != nil {
		t.Fatalf("%v; shown: %q", err, tt.Texts())
	}
}

func TestFriendsFilterAndOpenChat(t *testing.T) {
	a, tt := testApp(t)

	click(t, tt, "Friends")
	waitFor(t, tt, "friends", func() bool { return tt.HasText("Shorty") && tt.HasText("No chat history") })

	click(t, tt, "Search friends")
	tt.Type("stran")
	tt.Advance(300 * time.Millisecond)
	waitFor(t, tt, "the search", func() bool { return tt.HasText("stranger") && !tt.HasText("Shorty") })

	click(t, tt, "Clear")
	tt.Advance(300 * time.Millisecond)
	waitFor(t, tt, "all friends", func() bool { return tt.HasText("Shorty") })

	click(t, tt, "Shorty")
	waitFor(t, tt, "the chat", func() bool { return tt.HasExactText("Hello مرحبا 😂") })

	if a.section.Peek() != sectionChats {
		t.Errorf("section %d", a.section.Peek())
	}
}

func TestSnapsLinkToTheSameChat(t *testing.T) {
	_, tt := testApp(t)

	click(t, tt, "Snap history")
	waitFor(t, tt, "snaps", func() bool { return tt.HasText("Snap metadata") })

	if tt.HasExactText("long") {
		t.Error("a conversation without snaps is listed")
	}

	click(t, tt, "short")
	waitFor(t, tt, "the conversation", func() bool { return tt.HasText("1 snaps") })
	click(t, tt, "Show messages")
	waitFor(t, tt, "the chat", func() bool { return tt.HasExactText("Hello مرحبا 😂") })
}

func TestCallsLoadAsTheyScroll(t *testing.T) {
	_, tt := testApp(t)

	click(t, tt, "Calls")
	waitFor(t, tt, "calls", func() bool { return tt.HasText("100+ records") && tt.HasText("2026-0249") })

	for step := 0; !tt.HasExactText("Aswan"); step++ {
		if step > 500 {
			t.Fatalf("the last call never showed: %q", tt.Texts())
		}

		tt.Scroll(ui.Point{X: 600, Y: 500}, 0, 600)
		tt.Frame()
		time.Sleep(time.Millisecond)
	}

	if !tt.HasText("251 records") {
		t.Errorf("shown: %q", tt.Texts())
	}
}

func TestFirstImportAndFailedImport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "snaparser.db")
	a := newApp(path, nil)
	tt := ui.NewTester(a.view, 1200, 2400)

	t.Cleanup(func() {
		tt.Close()
		a.close()
	})

	picked := t.TempDir() // Not an export.
	a.choose = func(bool) (string, error) { return picked, nil }

	click(t, tt, "Choose folder…")
	waitFor(t, tt, "the refusal", func() bool { return tt.HasText("Could not load this export") })

	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a refused export left a database: %v", err)
	}

	picked = "../examples/jojo"

	click(t, tt, "Choose folder…")
	waitFor(t, tt, "the archive", func() bool { return tt.HasText("stardust.crusaders") && tt.HasText("@jotaro.kujo") })

	click(t, tt, "Account")
	waitFor(t, tt, "the account", func() bool { return tt.HasText("Device history") && tt.HasText("Account history") })
	click(t, tt, "Engagement")
	tt.Advance(time.Second)

	// A failed import keeps the archive open.
	picked = t.TempDir()

	click(t, tt, "Archive")
	click(t, tt, "Choose folder…")
	waitFor(t, tt, "the refusal", func() bool { return tt.HasText("Could not load this export") })
	click(t, tt, "Back to archive")
	click(t, tt, "Chats")
	waitFor(t, tt, "the old archive", func() bool {
		return a.chats.feed != nil && a.chats.feed.ready.Peek() && tt.HasText("stardust.crusaders")
	})

	click(t, tt, "Archive")
	click(t, tt, "Rebuild archive")
	waitFor(t, tt, "the rebuild", func() bool { return !a.setup.Peek() && a.chats.feed.ready.Peek() })

	if p := a.problem.Peek(); p != "" || !tt.HasText("stardust.crusaders") {
		t.Fatalf("problem %q, shown %q", p, tt.Texts())
	}

	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("signals read outside bindings at %v", u)
	}
}

func TestPlaceholdersSayWhatIsMissing(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}

	defer store.Close()

	history := parser.ChatHistory{"a": {
		{From: "a", MediaType: "TEXT", Created: "2026-01-01 08:00:00 UTC"},
		{From: "a", MediaType: "MEDIA", MediaIDS: "b~gone", Created: "2026-01-01 08:01:00 UTC"},
	}}

	if err := store.Import(context.Background(), parser.Backup{ChatHistory: &history}); err != nil {
		t.Fatal(err)
	}

	items, _, err := (&archive{store: store}).messages(context.Background(), 0, "", 0, 10)
	if err != nil {
		t.Fatal(err)
	}

	for _, m := range items {
		want := map[string]string{"TEXT": "Content not in export", "MEDIA": "Attachment unavailable"}[m.mediaType]

		if m.note != want {
			t.Errorf("%s says %q, want %q", m.mediaType, m.note, want)
		}
	}

	if len(items) != 2 {
		t.Errorf("%d messages", len(items))
	}
}

// One tag releases the command-line program and the app.
func TestVersionMatchesCommandLine(t *testing.T) {
	config, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatal(err)
	}

	var app struct{ Version string }

	if err := json.Unmarshal(config, &app); err != nil {
		t.Fatal(err)
	}

	source, err := os.ReadFile("../cmd/snaparser/main.go")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(source), fmt.Sprintf("const version = %q", app.Version)) {
		t.Errorf("mygo.json has version %s; cmd/snaparser/main.go another", app.Version)
	}
}
