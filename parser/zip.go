package parser

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// extractMarker records which zip produced an extracted export, so an
// unchanged zip is not extracted again and a foreign folder is never reused.
const extractMarker = ".snaparser-extract.json"

type extractRecord struct {
	Zip     string    `json:"zip"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
}

// IsZipExport reports whether path names a file (rather than a folder) and
// would therefore be extracted by ResolveExport.
func IsZipExport(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.Mode().IsRegular()
}

// ResolveExport returns the export root for path. A folder is returned as is;
// destination is ignored. A file is treated as a zipped Snapchat export and
// extracted by ExtractZip.
func ResolveExport(ctx context.Context, path, destination string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("open export: %w", err)
	}

	if info.IsDir() {
		return path, nil
	}

	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("export %q must be a folder or a .zip file", path)
	}

	return ExtractZip(ctx, path, destination)
}

// DefaultExtractDirectory is the folder beside the zip named after it without
// its extension: /downloads/mydata.zip extracts to /downloads/mydata.
func DefaultExtractDirectory(zipPath string) string {
	destination := strings.TrimSuffix(zipPath, filepath.Ext(zipPath))

	if destination == zipPath || destination == "" {
		destination = zipPath + "-export"
	}

	return destination
}

// ExtractZip extracts a zipped Snapchat export and returns the absolute export
// root, which contains json/ and chat_media/. The zip may hold the export at its
// top level or inside a single top-level folder. An empty destination selects
// DefaultExtractDirectory.
//
// Files are extracted to a hidden staging folder beside destination, which is
// renamed into place only after the export layout is confirmed, so a failed or
// cancelled extraction leaves nothing behind. An existing destination is reused
// without extracting when it came from the same zip (path, size, and
// modification time); any other existing, nonempty destination is refused.
func ExtractZip(ctx context.Context, zipPath, destination string) (string, error) {
	zipPath, err := filepath.Abs(zipPath)
	if err != nil {
		return "", fmt.Errorf("resolve zip path: %w", err)
	}

	info, err := os.Stat(zipPath)
	if err != nil {
		return "", fmt.Errorf("open zip: %w", err)
	}

	if strings.TrimSpace(destination) == "" {
		destination = DefaultExtractDirectory(zipPath)
	}

	destination, err = filepath.Abs(destination)
	if err != nil {
		return "", fmt.Errorf("resolve extraction destination: %w", err)
	}

	record := extractRecord{Zip: zipPath, Size: info.Size(), ModTime: info.ModTime().UTC()}

	existing, err := os.Stat(destination)

	switch {
	case err == nil:
		if !existing.IsDir() {
			return "", fmt.Errorf("extraction destination %q exists and is not a folder", destination)
		}

		if extractedFrom(destination, record) {
			return destination, nil
		}

		entries, err := os.ReadDir(destination)
		if err != nil {
			return "", fmt.Errorf("read extraction destination: %w", err)
		}

		if len(entries) != 0 {
			return "", fmt.Errorf("extraction destination %q already exists and was not extracted from this zip; choose another destination or remove it", destination)
		}

		if err := os.Remove(destination); err != nil {
			return "", fmt.Errorf("replace empty extraction destination: %w", err)
		}

	case !errors.Is(err, os.ErrNotExist):
		return "", fmt.Errorf("check extraction destination: %w", err)
	}

	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("open zip %q: %w", zipPath, err)
	}

	defer reader.Close()

	parent := filepath.Dir(destination)

	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", fmt.Errorf("create extraction destination: %w", err)
	}

	staging, err := os.MkdirTemp(parent, "."+filepath.Base(destination)+".extracting-")
	if err != nil {
		return "", fmt.Errorf("create extraction folder: %w", err)
	}

	// After a successful rename this removes only leftovers such as __MACOSX.
	defer os.RemoveAll(staging)

	if err := extractFiles(ctx, &reader.Reader, staging); err != nil {
		return "", fmt.Errorf("extract %q: %w", zipPath, err)
	}

	root, err := zipExportRoot(staging)
	if err != nil {
		return "", err
	}

	// A zip omits empty folders, so an export without attachments has no
	// chat_media/ entry.
	if err := os.MkdirAll(filepath.Join(root, "chat_media"), 0o755); err != nil {
		return "", fmt.Errorf("create chat_media: %w", err)
	}

	marker, err := json.Marshal(record)
	if err != nil {
		return "", err
	}

	if err := os.WriteFile(filepath.Join(root, extractMarker), marker, 0o644); err != nil {
		return "", fmt.Errorf("record extraction: %w", err)
	}

	if err := os.Rename(root, destination); err != nil {
		return "", fmt.Errorf("move extracted export into place: %w", err)
	}

	return destination, nil
}

func extractedFrom(directory string, want extractRecord) bool {
	data, err := os.ReadFile(filepath.Join(directory, extractMarker))
	if err != nil {
		return false
	}

	var got extractRecord

	return json.Unmarshal(data, &got) == nil &&
		got.Zip == want.Zip && got.Size == want.Size && got.ModTime.Equal(want.ModTime)
}

func extractFiles(ctx context.Context, archive *zip.Reader, directory string) error {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}

	defer root.Close()

	for _, file := range archive.File {
		if err := ctx.Err(); err != nil {
			return err
		}

		name := strings.TrimSuffix(file.Name, "/")

		if name == "" || name == "__MACOSX" || strings.HasPrefix(name, "__MACOSX/") {
			continue
		}

		// os.Root also confines every operation below to directory.
		if !fs.ValidPath(name) || strings.Contains(name, `\`) {
			return fmt.Errorf("unsafe path %q in zip", file.Name)
		}

		path := filepath.FromSlash(name)
		mode := file.Mode()

		if mode.IsDir() {
			if err := root.MkdirAll(path, 0o755); err != nil {
				return err
			}

			continue
		}

		// Snapchat exports contain only folders and regular files; skip links.
		if !mode.IsRegular() {
			continue
		}

		if dir := filepath.Dir(path); dir != "." {
			if err := root.MkdirAll(dir, 0o755); err != nil {
				return err
			}
		}

		if err := extractFile(ctx, root, file, path); err != nil {
			return err
		}
	}

	return nil
}

func extractFile(ctx context.Context, root *os.Root, file *zip.File, path string) error {
	source, err := file.Open()
	if err != nil {
		return fmt.Errorf("read %s: %w", file.Name, err)
	}

	defer source.Close()

	target, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("create %s: %w", file.Name, err)
	}

	_, copyErr := io.Copy(target, contextReader{ctx, source})

	closeErr := target.Close()

	if copyErr != nil {
		return fmt.Errorf("extract %s: %w", file.Name, copyErr)
	}

	if closeErr != nil {
		return fmt.Errorf("write %s: %w", file.Name, closeErr)
	}

	if !file.Modified.IsZero() {
		_ = root.Chtimes(path, file.Modified, file.Modified)
	}

	return nil
}

// zipExportRoot finds json/ at the top of the extraction or
// inside its only top-level folder.
func zipExportRoot(directory string) (string, error) {
	if isExportRoot(directory) {
		return directory, nil
	}

	entries, err := os.ReadDir(directory)
	if err != nil {
		return "", err
	}

	var folders []string

	for _, entry := range entries {
		if entry.IsDir() {
			folders = append(folders, entry.Name())
		}
	}

	if len(folders) == 1 {
		if nested := filepath.Join(directory, folders[0]); isExportRoot(nested) {
			return nested, nil
		}
	}

	return "", errors.New("zip does not contain a Snapchat export: expected json/ at its top level or inside one top-level folder")
}

func isExportRoot(directory string) bool {
	info, err := os.Stat(filepath.Join(directory, "json"))

	return err == nil && info.IsDir()
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}

	return r.reader.Read(p)
}
