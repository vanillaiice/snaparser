package parser

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// writeZip creates a zip of the given entries; names ending in / are folders.
func writeZip(t *testing.T, path string, entries map[string]string) {
	t.Helper()

	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	writer := zip.NewWriter(file)

	for name, content := range entries {
		w, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func exportEntries(prefix string) map[string]string {
	entries := map[string]string{prefix + "chat_media/2025-01-01_b~a.jpg": "picture"}

	for name := range parsers {
		entries[prefix+"json/"+name] = `{}`
	}

	return entries
}

func TestExtractZipLayoutsAndDefaultDestination(t *testing.T) {
	for _, prefix := range []string{"", "mydata~1700000000/"} {
		directory := t.TempDir()
		zipPath := filepath.Join(directory, "mydata.zip")

		entries := exportEntries(prefix)
		entries["__MACOSX/._junk"] = "junk"

		writeZip(t, zipPath, entries)

		root, err := ResolveExport(context.Background(), zipPath, "")
		if err != nil {
			t.Fatalf("prefix %q: %v", prefix, err)
		}

		if want := filepath.Join(directory, "mydata"); root != want {
			t.Fatalf("prefix %q: extracted to %q, want %q", prefix, root, want)
		}

		if _, err := LoadBackup(root); err != nil {
			t.Fatalf("prefix %q: extracted export does not load: %v", prefix, err)
		}

		if data, err := os.ReadFile(filepath.Join(root, "chat_media", "2025-01-01_b~a.jpg")); err != nil || string(data) != "picture" {
			t.Fatalf("prefix %q: media not extracted: %q %v", prefix, data, err)
		}

		leftovers, _ := filepath.Glob(filepath.Join(directory, ".mydata.extracting-*"))
		if _, err := os.Stat(filepath.Join(root, "__MACOSX")); len(leftovers) != 0 || err == nil {
			t.Fatalf("prefix %q: staging or __MACOSX left behind: %v", prefix, leftovers)
		}
	}
}

func TestExtractZipDestinationOverrideAndReuse(t *testing.T) {
	directory := t.TempDir()
	zipPath := filepath.Join(directory, "export.zip")
	destination := filepath.Join(t.TempDir(), "nested", "archive")

	writeZip(t, zipPath, exportEntries(""))

	root, err := ExtractZip(context.Background(), zipPath, destination)
	if err != nil || root != destination {
		t.Fatalf("override destination: %q, %v", root, err)
	}

	sentinel := filepath.Join(root, "kept.txt")

	if err := os.WriteFile(sentinel, nil, 0600); err != nil {
		t.Fatal(err)
	}

	// The same unchanged zip reuses its extraction instead of failing.
	if again, err := ExtractZip(context.Background(), zipPath, destination); err != nil || again != destination {
		t.Fatalf("unchanged zip was not reused: %q, %v", again, err)
	}

	if _, err := os.Stat(sentinel); err != nil {
		t.Fatal("reusing an extraction must not re-extract it")
	}

	// A changed zip must not silently reuse or overwrite the old extraction.
	later := time.Now().Add(time.Hour)

	if err := os.Chtimes(zipPath, later, later); err != nil {
		t.Fatal(err)
	}

	if _, err := ExtractZip(context.Background(), zipPath, destination); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("changed zip must refuse the existing destination: %v", err)
	}

	// An empty folder is an acceptable destination.
	empty := t.TempDir()

	if root, err := ExtractZip(context.Background(), zipPath, empty); err != nil || root != empty {
		t.Fatalf("empty destination: %q, %v", root, err)
	}
}

func TestExtractZipRejectsUnsafeOrInvalidArchives(t *testing.T) {
	directory := t.TempDir()

	cases := map[string]map[string]string{
		"escape":     {"../escape.txt": "x", "json/account.json": "{}", "chat_media/": ""},
		"not export": {"photos/a.jpg": "x"},
		"two roots":  {"a/json/account.json": "{}", "b/json/account.json": "{}"},
	}

	for name, entries := range cases {
		zipPath := filepath.Join(directory, strings.ReplaceAll(name, " ", "-")+".zip")
		destination := filepath.Join(directory, "out-"+strings.ReplaceAll(name, " ", "-"))

		writeZip(t, zipPath, entries)

		_, err := ExtractZip(context.Background(), zipPath, destination)
		if err == nil {
			t.Errorf("%s: extraction must fail", name)
		} else if name == "escape" && !strings.Contains(err.Error(), "insecure") && !strings.Contains(err.Error(), "unsafe") {
			t.Errorf("escape: failed for the wrong reason: %v", err)
		}

		if _, err := os.Stat(destination); err == nil {
			t.Errorf("%s: failed extraction created its destination", name)
		}
	}

	if _, err := os.Stat(filepath.Join(filepath.Dir(directory), "escape.txt")); err == nil {
		t.Fatal("zip entry escaped the extraction folder")
	}

	notZip := filepath.Join(directory, "notes.zip")

	if err := os.WriteFile(notZip, []byte("not a zip"), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := ResolveExport(context.Background(), notZip, ""); err == nil {
		t.Fatal("a non-zip file must be rejected")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	zipPath := filepath.Join(directory, "valid.zip")

	writeZip(t, zipPath, exportEntries(""))

	if _, err := ExtractZip(ctx, zipPath, ""); err == nil {
		t.Fatal("cancelled extraction must fail")
	}

	if _, err := os.Stat(filepath.Join(directory, "valid")); err == nil {
		t.Fatal("cancelled extraction created its destination")
	}
}

func TestExtractZipCreatesMissingChatMedia(t *testing.T) {
	entries := map[string]string{}

	for name := range parsers {
		entries["json/"+name] = `{}`
	}

	zipPath := filepath.Join(t.TempDir(), "nomedia.zip")

	writeZip(t, zipPath, entries)

	root, err := ExtractZip(context.Background(), zipPath, "")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := LoadBackup(root); err != nil {
		t.Fatalf("export without attachments must load: %v", err)
	}
}

func TestResolveExportReturnsFoldersUnchanged(t *testing.T) {
	directory := backupDirectory(t)

	if root, err := ResolveExport(context.Background(), directory, "/ignored"); err != nil || root != directory {
		t.Fatalf("folder export: %q, %v", root, err)
	}

	if _, err := ResolveExport(context.Background(), filepath.Join(directory, "missing"), ""); err == nil {
		t.Fatal("a missing export must fail")
	}
}

func TestExtractZipKeepsDifferentFilesOfOneName(t *testing.T) {
	extract := func(repeated string, contents ...string) (string, error) {
		path := filepath.Join(t.TempDir(), "mydata.zip")

		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}

		defer file.Close()

		writer := zip.NewWriter(file)

		for i, content := range append([]string{"{}"}, contents...) {
			name := repeated

			if i == 0 {
				name = "json/account.json"
			}

			w, err := writer.Create(name)
			if err != nil {
				t.Fatal(err)
			}

			if _, err := w.Write([]byte(content)); err != nil {
				t.Fatal(err)
			}
		}

		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}

		return ExtractZip(context.Background(), path, "")
	}

	root, err := extract("chat_media/2016-02-02_video~zip-A.mp4", "one", "one", "two", "two", "three")
	if err != nil {
		t.Fatal(err)
	}

	index, err := NewMediaIndex(filepath.Join(root, "chat_media"))
	if err != nil {
		t.Fatal(err)
	}

	var got []string

	for _, path := range (Chat{Created: "2016-02-02 10:00:00 UTC", MediaIDS: "video~zip-A"}).ResolveMediaPaths(index) {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		got = append(got, string(content))
	}

	slices.Sort(got)

	if !slices.Equal(got, []string{"one", "three", "two"}) {
		t.Fatalf("attachments %q", got)
	}

	if _, err := extract("json/friends.json", "{}", "[]"); err == nil || !strings.Contains(err.Error(), "different files named json/friends.json") {
		t.Fatalf("ambiguous json: %v", err)
	}
}
