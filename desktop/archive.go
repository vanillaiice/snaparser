package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/vanillaiice/snaparser/v2/db"
	"github.com/vanillaiice/snaparser/v2/parser"
)

const pageSize = 60

// archive is an imported export: its database and its attachments' index.
type archive struct {
	store        *db.DB
	source       string // the export's folder
	media        parser.MediaIndex
	mediaProblem string

	account     *parser.Account
	snapProfile *parser.SnapProfile
	userProfile *parser.UserProfile
	changes     []db.AccountChange

	conversations, snapConversations []db.Conversation
	names                            map[int64]string
}

type message struct {
	id           int64
	conversation int64
	from         string
	title        string
	text         string
	mediaType    string
	note         string // stands in for a message with nothing to show
	day          string
	clock        string
	saved        bool
	outgoing     bool
	attachments  []attachment
}

type attachment struct {
	kind string // image, video, audio, or file
	path string
}

// errNoArchive means there is nothing to show until an export is imported.
var errNoArchive = errors.New("no archive")

// openArchive opens an existing database. It never creates one.
func openArchive(ctx context.Context, path string) (*archive, error) {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errNoArchive
		}

		return nil, err
	}

	store, err := db.Open(path)
	if err != nil {
		return nil, err
	}

	imported, err := store.HasImport(ctx)
	if err == nil && !imported {
		err = errNoArchive
	}

	var a *archive

	if err == nil {
		a, err = loadArchive(ctx, store)
	}

	if err != nil {
		store.Close()

		return nil, err
	}

	return a, nil
}

// importExport replaces the archive at path with an export folder or .zip and
// returns it. store is the open database, or nil to open or create it once the
// export proved valid. A failed import leaves the previous archive as it was.
func importExport(ctx context.Context, store *db.DB, path, export string, stage func(string)) (*archive, error) {
	extractTo := ""

	if parser.IsZipExport(export) {
		stage("Extracting the zip export")

		name := filepath.Base(export)
		extractTo = filepath.Join(filepath.Dir(path), strings.TrimSuffix(name, filepath.Ext(name)))
	}

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}

	directory, err := parser.ResolveExport(ctx, export, extractTo)
	if err != nil {
		return nil, fmt.Errorf("could not open this export: %w", err)
	}

	stage("Reading and validating export files")

	backup, err := parser.LoadBackup(directory)
	if err != nil {
		return nil, fmt.Errorf("could not load this export: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	stage("Saving the archive")

	opened := store == nil

	if opened {
		if store, err = db.Open(path); err != nil {
			return nil, fmt.Errorf("could not create the archive database: %w", err)
		}
	}

	if err = store.Import(ctx, backup); err != nil {
		err = fmt.Errorf("could not save this export; the previous archive is unchanged: %w", err)
	}

	var a *archive

	if err == nil {
		a, err = loadArchive(ctx, store)
	}

	if err != nil {
		if opened {
			store.Close()
		}

		return nil, err
	}

	return a, nil
}

// loadArchive reads what is small enough to keep in memory. Messages, friends
// and calls load by page as they show.
func loadArchive(ctx context.Context, store *db.DB) (*archive, error) {
	a := &archive{store: store, names: make(map[int64]string)}

	var err error

	if a.account, err = optional(store.GetAccount(ctx)); err != nil {
		return nil, err
	}

	if a.snapProfile, err = optional(store.GetSnapProfile(ctx)); err != nil {
		return nil, err
	}

	if a.userProfile, err = optional(store.GetUserProfile(ctx)); err != nil {
		return nil, err
	}

	if a.changes, err = all(ctx, store.ListAccountChanges); err != nil {
		return nil, err
	}

	if a.conversations, err = all(ctx, store.ListConversations); err != nil {
		return nil, err
	}

	if a.snapConversations, err = all(ctx, store.ListSnapConversations); err != nil {
		return nil, err
	}

	for _, c := range a.conversations {
		a.names[c.ID] = c.Key
	}

	if a.source, err = store.GetExportDirectory(ctx); err != nil {
		return nil, err
	}

	if a.source != "" {
		// Conversations stay readable when the export folder moved.
		if a.media, err = parser.NewMediaIndex(filepath.Join(a.source, "chat_media")); err != nil {
			a.mediaProblem = "Attachments are unavailable: the export folder has moved"
		}
	}

	return a, nil
}

func optional[T any](value *T, err error) (*T, error) {
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	return value, err
}

func all[T any](ctx context.Context, list func(context.Context, db.Pagination) ([]T, error)) ([]T, error) {
	const limit = 500

	var items []T

	for {
		page, err := list(ctx, db.Pagination{Limit: limit, Offset: len(items)})
		if err != nil {
			return nil, err
		}

		items = append(items, page...)

		if len(page) < limit {
			return items, nil
		}
	}
}

// snaps returns a page of snap history as messages, as messages does chats.
func (a *archive) snaps(ctx context.Context, conversation int64, query string, offset, limit int) ([]*message, bool, error) {
	snaps, err := a.store.ListSnaps(ctx, db.MessageOptions{
		Pagination:     db.Pagination{Limit: limit + 1, Offset: offset},
		ConversationID: conversation,
		Query:          searchQuery(query),
	})
	if err != nil {
		return nil, false, err
	}

	items := make([]*message, 0, len(snaps))

	for _, snap := range snaps[:min(len(snaps), limit)] {
		m := &message{
			id: snap.ID, conversation: snap.ConversationID, from: first(snap.From, "Unknown sender"),
			title: snap.ConversationKey, mediaType: first(snap.MediaType, "Media"), outgoing: snap.IsSender,
			note: "Snap metadata",
		}

		if snap.ConversationTitle != nil {
			m.title = first(*snap.ConversationTitle, m.title)
		}

		m.day, m.clock = messageDate(snap.Created, snap.CreatedMicroseconds)

		items = append(items, m)
	}

	return items, len(snaps) > limit, nil
}

// messages returns up to pageSize messages, newest first (or best match first
// with a query), and whether more follow.
func (a *archive) messages(ctx context.Context, conversation int64, query string, offset, limit int) ([]*message, bool, error) {
	chats, err := a.store.ListChats(ctx, db.MessageOptions{
		Pagination:     db.Pagination{Limit: limit + 1, Offset: offset},
		ConversationID: conversation,
		Query:          searchQuery(query),
	})
	if err != nil {
		return nil, false, err
	}

	more := len(chats) > limit

	items := make([]*message, 0, len(chats))

	for _, c := range chats[:min(len(chats), limit)] {
		m := &message{
			id: c.ID, conversation: c.ConversationID, from: first(c.From, "Unknown sender"),
			title: a.names[c.ConversationID], mediaType: first(c.MediaType, "Media"),
			saved: c.IsSaved, outgoing: c.IsSender, note: "Attachment unavailable",
		}

		// Snapchat leaves the text of some messages out, as unsaved ones.
		if strings.TrimSpace(c.MediaIDS) == "" {
			m.note = "Content not in export"
		}

		if c.Content != nil {
			m.text = *c.Content
		}

		if c.ConversationTitle != nil {
			m.title = first(*c.ConversationTitle, m.title)
		}

		m.day, m.clock = messageDate(c.Created, c.CreatedMicrosecond)

		for _, path := range c.ResolveMediaPaths(a.media) {
			m.attachments = append(m.attachments, attachment{attachmentKind(path, c.MediaType), path})
		}

		items = append(items, m)
	}

	return items, more, nil
}

func attachmentKind(path, mediaType string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif":
		return "image"

	case ".mp4", ".webm", ".mov":
		// Voice notes come in MP4 containers too, without a picture.
		if strings.EqualFold(strings.TrimSpace(mediaType), "NOTE") {
			return "audio"
		}

		return "video"

	case ".mp3", ".ogg", ".wav", ".m4a", ".aac", ".flac":
		return "audio"
	}

	return "file"
}

// searchQuery matches literal word prefixes, never raw FTS syntax, as the WebUI.
func searchQuery(q string) string {
	words := strings.Fields(q)

	for i, word := range words {
		words[i] = `"` + strings.ReplaceAll(word, `"`, `""`) + `"*`
	}

	return strings.Join(words, " AND ")
}

func messageDate(raw string, microseconds int64) (day, clock string) {
	t := time.UnixMicro(microseconds).UTC()

	if microseconds == 0 {
		var err error

		if t, err = time.Parse("2006-01-02 15:04:05 MST", raw); err != nil {
			return "Date unknown", first(raw, "Time unknown")
		}
	}

	return t.Format(time.DateOnly), t.Format(time.TimeOnly)
}

func first(values ...string) string {
	i := slices.IndexFunc(values, func(v string) bool { return strings.TrimSpace(v) != "" })
	if i < 0 {
		return ""
	}

	return values[i]
}
