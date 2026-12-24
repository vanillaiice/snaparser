# Changelog

## Unreleased

### Added

- An experimental native desktop app for Linux, macOS and Windows, with the same
  sections as the web app and no browser or local server. It is built with MyGo,
  which is in beta and not stable yet. See `desktop/README.md`.

## 2.1.2

### Security

- The server now refuses requests addressed to unknown host names. Previously, a
  malicious website could use DNS rebinding to read the archive through your
  browser while Snaparser was running. `localhost` and IP addresses work as
  before. If you open Snaparser under another name, such as a LAN name or behind
  a reverse proxy, add it to `--allowed-hosts` or `allowed_hosts` under `[server]`.

### Fixed

- Import export zips that list the same file name more than once, which failed
  with "file exists". Exact duplicates are skipped, and different attachments
  sharing a name are all kept and shown.
- Messages whose content Snapchat left out of the export now say "Content not in
  export" instead of "Attachment unavailable".

## 2.1.1

### Changed

- The JoJo demo export now tells a day-by-day Egypt trip, with personalised chats,
  calls, snaps, friends and account data, and twelve real, freely licensed
  photographs attached to the conversations (credits in
  `examples/jojo/chat_media/CREDITS.md`). Screenshots were retaken.
- The demo export is now an optional separate download,
  `snaparser_<version>_demo.zip`, importable directly with `--data`, instead of
  being copied into all six platform archives. Those archives are about 2 MB
  smaller.

## 2.1.0

### Added

- Import a Snapchat export `.zip` directly. On the command line, pass it to
  `--data`; it unzips beside the zip, or to `--extract-to` / the `extract_to`
  TOML key. Unzipping is staged and confined to the destination, and an
  unchanged zip reuses its earlier extraction instead of unzipping again.
- Simpler browser setup: choose the zip with the native file picker and click
  **Open archive**. It unzips into a folder beside the database and the uploaded
  copy is deleted. **More options** holds the **Unzip to** folder, opening a zip
  or unzipped export by path, and the folder browser, which now lists zips.

## 2.0.1

### Added

- Running `snaparser` with no command now serves the archive and opens the
  browser, so double-clicking the binary works on Windows. macOS release
  archives include a double-clickable `Snaparser.command`. `serve` gains `--open`.

## 2.0.0

### Added

- A local SQLite archive and embedded HTMX browser in one Go binary.
- Atomic imports that validate exports before replacing the current archive.
- Chat search, chronological conversation history, older-history loading, and
  links from search results to surrounding messages.
- Images, videos, audio notes, and downloads served from the original export.
- Friends with category filters and links to their chat conversations.
- Snap history with conversation navigation, incoming/outgoing bubbles, search,
  surrounding-snap links, and older-history loading.
- Call history with direction filters and literal text search.
- Account, device, login and profile details, aligned history tables, and compact
  expandable profile collections with entry counts.
- System, Light, and Dark themes, mobile layouts, and native links/forms.
- Optional TOML configuration through urfave/cli v3 and its TOML value sources,
  with explicit CLI flags taking precedence over the file and built-in defaults.
- Configurable HTTP and graceful-shutdown timeouts.
- Browser setup when no archive exists, with an export path field and server-side
  folder browser, background import progress, and automatic navigation to the app.
- Archive controls to select another export or rebuild from the saved source
  without restarting. Failed operations preserve the working archive and media.
- Recovery through folder reselection when a saved export has moved.
- Release archives for Linux, macOS, and Windows on amd64 and arm64, with an
  example configuration, documentation, licenses, and SHA-256 checksums.
- A fictional JoJo-themed demo export with attachments and README screenshots
  covering chats, friends, snap history, calls, and account details.

### Changed

- The Go module and package imports now use `github.com/vanillaiice/snaparser/v2`.
- The CLI now uses `import` and `serve`. The pre-2.0 parsing commands and flags
  have been replaced; see the README for current usage.
- Imports represent one complete backup. A new import replaces previous data;
  omitted sections of programmatic partial imports are cleared.
- Attachments remain in the original export instead of being copied into SQLite.
- Release builds and packaging run entirely from the Makefile using standard
  archive and checksum tools.

### Fixed

- Returning from archive setup through the logo restores the full app header,
  including its Archive button. The in-page folder browser is visible immediately in setup.
- Millisecond timestamps mislabeled as microseconds, including existing archives.
- In-memory databases losing their migrated schema.
- Regression coverage for archive replacement, rollback of data and search
  indexes, profile/friend round trips, configuration, and navigation.
- Tests no longer require a private Snapchat export.

### Current scope

- Eight supported JSON files are imported. Additional JSON files are validated
  but not imported; parser sections still represented by TODO types are omitted.
- Snap history contains metadata rather than attachment IDs.
- Export directories must remain at their recorded location for media playback.
