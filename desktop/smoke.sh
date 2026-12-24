#!/usr/bin/env bash
# Starts the real app, imports the demo export, and saves a picture of each
# section in smoke/. It needs a display: on a Linux server, use xvfb-run.
set -euo pipefail
cd "$(dirname "$0")"

rm -rf smoke
mkdir smoke

exe=$(go env GOEXE)
go build -tags e2e -o "smoke/app$exe" .
go build -o "smoke/auto$exe" github.com/egoist/mygo/plugins/automation/cmd/mygo-automation

MYGO_AUTOMATION=smoke/app.sock "smoke/app$exe" -db smoke/demo.db -data ../examples/jojo >smoke/app.log 2>&1 &
app=$!
trap 'status=$?; kill $app 2>/dev/null || true; [ $status = 0 ] || cat smoke/app.log' EXIT

auto() { "smoke/auto$exe" "$@" --session snaparser-smoke; }

for _ in $(seq 60); do
	auto open --socket smoke/app.sock >/dev/null 2>&1 && break
	kill -0 $app
	sleep 0.5
done

# section|text it must show
while IFS='|' read -r section text; do
	if [ "$section" != Chats ]; then
		tab=$(auto snapshot | grep -F "[tab] \"$section\"" | grep -oE '@e[0-9]+')
		auto press "$tab" --settle >/dev/null
	fi

	auto wait --text "$text" --timeout 30s
	auto screenshot "smoke/${section// /-}.png"
done <<'SECTIONS'
Chats|stardust.crusaders
Friends|bruno.bucciarati
Snap history|Snap metadata
Calls|COMPLETED
Account|Stardust Communicator
SECTIONS

echo "The app opened the demo and showed every section."
