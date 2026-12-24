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

## Development

It is a separate module because MyGo needs Go 1.27.3 and is in beta; the root
module's requirements and `make check` do not include it. Run its checks here:

```sh
go test . && go vet . && go tool mygo vet .
./smoke.sh   # opens the demo in the real app and saves pictures in smoke/
```

CI runs these on Linux, macOS and Windows and keeps the pictures. `smoke.sh`
builds with `-tags e2e`, which adds MyGo's automation plugin; normal builds do
not contain it.

## Packages

`mygo.json` has the name, version and icon. This writes packages in `build/`:

```sh
go tool mygo build                              # for this machine
go tool mygo build -platform windows/amd64,linux/arm64
```

Disk images need macOS, and Windows installers need
[NSIS](https://nsis.sourceforge.io) outside Windows; CI builds them all. The
packages are not signed with a paid certificate. On macOS, after the first
launch is refused, allow the app under System Settings → Privacy & Security. On
Windows, choose **More info → Run anyway**.

## Requirements

On Linux it needs GTK 4, and GStreamer with its H.264 plugins for video. Voice
notes open in the system's player: MyGo's video player rejects files without a
picture on Linux.
