# JoJo demo export

A fictional Snapchat-style export inspired by *JoJo's Bizarre Adventure*, used
for the screenshots in the main README. The conversations are original demo
dialogue; the account details, activity, and contact information are made up.
Characters from different parts share this deliberately imaginary trip: eight
days in Egypt, from Tokyo and Cairo to Luxor, Aswan and Abu Simbel.

The demo is an optional download, `snaparser_<version>_demo.zip`, on the
releases page. It is not inside the platform archives. Import it directly:

```sh
./snaparser serve --data ./snaparser_2.1.2_demo.zip --db ./jojo-demo.db
# Open http://127.0.0.1:8080 and select stardust.crusaders.
```

On Windows, use `.\snaparser.exe` in place of `./snaparser`. The zip unpacks into
a `snaparser_2.1.2_demo` folder beside it. Keep that folder in place while
browsing attachments. The demo is not embedded in the executable.

From the repository root of a source checkout:

```sh
go run ./cmd/snaparser serve --data ./examples/jojo --db ./jojo-demo.db
# Open http://127.0.0.1:8080 and select stardust.crusaders.
```

Use the separate demo database to keep your own archive. The export includes all
eight supported JSON files, twelve real photographs that appear in the chats
(credited in `chat_media/CREDITS.md`), a route-map image, and a downloadable
travel checklist.
Keep this directory in place while browsing its attachments. The same folder can
also be selected through the app's Archive page.
