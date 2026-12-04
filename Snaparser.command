#!/bin/sh
# Double-click in Finder to start Snaparser (macOS). Opens the archive in your browser.
cd "$(dirname "$0")" || exit 1
./snaparser
