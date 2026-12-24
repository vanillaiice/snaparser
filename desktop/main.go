// Snaparser's native desktop app. MyGo draws
// it on the GPU; there is no webview, HTML, or local server.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	log.SetFlags(0)

	config, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}

	config = filepath.Join(config, "snaparser")

	path := flag.String("db", filepath.Join(config, "snaparser.db"), "archive database")
	data := flag.String("data", "", "import this export folder or .zip, replacing the archive in -db")

	flag.Parse()

	archive, err := openArchive(context.Background(), *path)

	a := newApp(*path, archive)

	if err != nil && !errors.Is(err, errNoArchive) {
		a.problem.Set("Could not open the archive: " + err.Error())
	}

	defer a.close()

	a.pending = *data
	a.openFile = mygo.Shell.OpenPath
	a.showFile = mygo.Shell.RevealItem

	themeFile := filepath.Join(config, "theme")

	if saved, err := os.ReadFile(themeFile); err == nil {
		if theme := strings.TrimSpace(string(saved)); theme == "light" || theme == "dark" {
			a.theme.Set(theme)
		}
	}

	a.saveTheme = func(theme string) {
		err := os.MkdirAll(config, 0700)
		if err == nil {
			err = os.WriteFile(themeFile, []byte(theme+"\n"), 0600)
		}

		if err != nil {
			log.Printf("save theme: %v", err)
		}
	}

	mygo.App.WhenReady(func() {
		window := mygo.NewWindow(mygo.WindowOptions{
			Title: "Snaparser", Width: 1280, Height: 860, MinWidth: 760, MinHeight: 480,
			StateKey: "main", Content: ui.View(a.view),
		})

		a.choose = func(folder bool) (string, error) {
			options := mygo.OpenDialogOptions{Parent: window, Title: "Choose your Snapchat export", Directory: folder}

			if !folder {
				options.Filters = []mygo.FileFilter{{Name: "Snapchat export", Extensions: []string{"zip"}}}
			}

			paths, err := mygo.Dialog.Open(options)
			if err != nil || len(paths) == 0 {
				return "", err
			}

			return paths[0], nil
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Print(err)
	}
}
