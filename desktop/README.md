# Snaparser desktop

A native version of the web app, in Go: chats, friends, snap history, calls, account
and importing exports. [MyGo](https://mygo.run) draws it on
the GPU: there is no webview, HTML, or local server. It uses the `parser` and `db`
packages directly.

```sh
cd desktop
go run .                                                   # your archive, or the import screen
go run . -data ../examples/jojo -db /tmp/jojo-desktop.db  # try it with the demo export
```

The archive is `snaparser/snaparser.db` in your user configuration folder, or the
file given to `-db`. Importing, from the window or with `-data`, **replaces** it; an
import that fails leaves it as it was. A `.zip` is unzipped next to the database.

It is a separate module because MyGo needs Go 1.27.3 and is in beta; the root
module's requirements and `make check` do not include it. Run its tests here:

```sh
go test ./... && go vet ./...
```

`-tags e2e` builds in MyGo's automation plugin, to drive the window from scripts.

On Linux it needs GTK 4, and GStreamer with its H.264 plugins for video. Voice
notes open in the system's player: MyGo's video player rejects files without a
picture on Linux.
