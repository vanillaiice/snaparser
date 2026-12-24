package main

import (
	"context"
	_ "embed"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/vanillaiice/snaparser/v2/db"
)

const icon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">`

var (
	//go:embed logo.svg
	logoSVG []byte

	logo         = ui.MustParseSVG(logoSVG)
	searchIcon   = ui.MustParseSVG([]byte(icon + `<circle cx="10.5" cy="10.5" r="6.5"/><path d="m16 16 5 5"/></svg>`))
	bookmarkIcon = ui.MustParseSVG([]byte(icon + `<path d="M6 3h12v18l-6-4-6 4V3Z"/></svg>`))
	imageIcon    = ui.MustParseSVG([]byte(icon + `<rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="8" cy="8" r="1.5"/><path d="m3 17 5-5 4 4 4-6 5 7"/></svg>`))
)

const (
	sectionChats = iota
	sectionFriends
	sectionSnaps
	sectionCalls
	sectionAccount
)

var sectionNames = []string{"Chats", "Friends", "Snap history", "Calls", "Account"}

// app is the window's state. Its fields belong to the main thread.
type app struct {
	path    string // the database
	archive *ui.Signal[*archive]
	section *ui.Signal[int]
	theme   *ui.Signal[string]

	chats, snaps *history

	setup   *ui.Signal[bool]   // the import screen shows
	stage   *ui.Signal[string] // what a running import does, or empty
	problem *ui.Signal[string]
	pending string // an export to import as the window opens

	ctx     context.Context
	cancel  context.CancelFunc
	imports sync.WaitGroup

	openFile, showFile func(path string) error
	choose             func(folder bool) (path string, err error)
	saveTheme          func(theme string)
}

// newApp shows archive, or the import screen without one.
func newApp(path string, archive *archive) *app {
	a := &app{
		path: path, archive: ui.NewSignal(archive), section: ui.NewSignal(sectionChats), theme: ui.NewSignal("system"),
		setup: ui.NewSignal(false), stage: ui.NewSignal(""), problem: ui.NewSignal(""),
		openFile: func(string) error { return nil }, showFile: func(string) error { return nil },
		choose: func(bool) (string, error) { return "", nil }, saveTheme: func(string) {},
	}

	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.useArchive(archive)

	return a
}

// useArchive starts the sections anew: IDs of another import mean nothing here.
func (a *app) useArchive(archive *archive) {
	if archive != nil {
		a.chats = newHistory(a, archive, sectionChats, "messages")
		a.snaps = newHistory(a, archive, sectionSnaps, "snaps")
		a.chats.other, a.snaps.other = a.snaps, a.chats
	}

	a.archive.Set(archive)
}

// close stops a running import, then closes the database. Call it once the
// window is gone.
func (a *app) close() {
	a.cancel()
	a.imports.Wait()

	if archive := a.archive.Peek(); archive != nil {
		archive.store.Close()
	}
}

// startImport replaces the archive with an export, off the main thread.
func (a *app) startImport(export string) {
	if a.stage.Peek() != "" {
		return
	}

	a.setup.Set(true)
	a.problem.Set("")
	a.stage.Set("Opening the export")

	c := ui.Current()

	var store *db.DB

	if now := a.archive.Peek(); now != nil {
		store = now.store
	}

	a.imports.Go(func() {
		stage := func(text string) { c.Post(func() { a.stage.Set(text) }) }

		archive, err := importExport(a.ctx, store, a.path, export, stage)

		if a.ctx.Err() != nil {
			// The app is quitting; nothing else would close a new database.
			if archive != nil && store == nil {
				archive.store.Close()
			}

			return
		}

		c.Post(func() {
			a.stage.Set("")

			if err != nil {
				a.problem.Set(strings.ToUpper(err.Error()[:1]) + err.Error()[1:])

				return
			}

			a.useArchive(archive)
			a.setup.Set(false)
		})
	})
}

func (a *app) view() {
	c := ui.Current()

	ui.Watch(a.theme.Get, func(theme, previous string) {
		switch theme {
		case "light":
			c.SetTheme(lightTheme)
		case "dark":
			c.SetTheme(darkTheme)
		default:
			c.SetTheme(nil)
			c.SetThemes(lightTheme, darkTheme)
		}

		if previous != "" {
			a.saveTheme(theme)
		}
	})

	if a.pending != "" {
		c.Post(func() { a.startImport(a.pending) }) // Once the view is built.
	}

	ui.Column().Style(page).Children(func() {
		a.header()

		ui.Show(func() bool { return a.setup.Get() || a.archive.Get() == nil }, a.setupView, func() {
			a.navigation()

			ui.Dynamic(func() {
				archive, section := a.archive.Get(), a.section.Get()

				ui.Untrack(func() struct{} {
					switch section {
					case sectionFriends:
						a.friendsView(archive)
					case sectionSnaps:
						a.snaps.view()
					case sectionCalls:
						callsView(archive)
					case sectionAccount:
						accountView(archive)
					default:
						a.chats.view()
					}

					return struct{}{}
				})
			})
		})
	})
}

func (a *app) header() {
	ui.Row().Style(topbar).Children(func() {
		ui.Image(logo).Style(s.Width(28), s.Height(28))
		ui.Text("snaparser").Style(brandS)
		ui.Spacer()

		ui.Text(func() string {
			if archive := a.archive.Get(); archive != nil && archive.account != nil {
				return "@" + archive.account.BasicInformation.Username
			}

			return ""
		}).Style(s.FontSize(12), s.TextColor(muted), s.SingleLine(true))

		ui.Show(func() bool { return a.archive.Get() != nil && !a.setup.Get() }, func() {
			ui.Button("Archive").Style(plainButton).OnClick(func() { a.setup.Set(true) })
		})

		ui.SelectNamed(a.theme, []string{"system", "light", "dark"}, func(v string) string {
			return strings.ToUpper(v[:1]) + v[1:]
		}).Label("Theme").Style(plainButton, s.Width(96))
	})
}

func (a *app) navigation() {
	tabs := ui.TabsBase(a.section)

	tabs.List.Style(s.Direction(s.Horizontal), s.Gap(4), s.Padding(8, 16, 0, 16), s.NoShrink(true)).Children(func() {
		for _, name := range sectionNames {
			tabs.Tab().Label(name).Style(tab).Children(func() { ui.Text(name).Style(s.NoWrap(true)) })
		}
	})
}

// setupView imports an export, first or in place of the archive shown.
func (a *app) setupView() {
	c := ui.Current()

	choose := func(folder bool) func() {
		return func() {
			go func() {
				path, err := a.choose(folder)

				c.Post(func() {
					if err != nil {
						a.problem.Set("Could not open the file dialog: " + err.Error())
					} else if path != "" {
						a.startImport(path)
					}
				})
			}()
		}
	}

	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Padding(32, 24)).Children(func() {
		ui.Column().Style(setupPanel).Selectable().OnFileDrop(func(files []string) {
			if len(files) == 1 {
				a.startImport(files[0])
			} else {
				a.problem.Set("Drop one .zip or one unzipped export folder.")
			}
		}).Children(func() {
			archive := a.archive.Peek()
			title, help := "Open your Snapchat export", "Choose the .zip you downloaded from Snapchat, or its unzipped folder. You can also drop it here."

			if archive != nil {
				title, help = "Manage archive", "Open a different export, or rebuild this one. Either replaces the archive shown."
			}

			ui.Text(title).Style(s.FontSize(20), s.FontWeight(s.Semibold))
			ui.Text(help).Style(s.TextColor(muted), s.LineHeight(1.6))

			ui.Show(func() bool { return a.problem.Get() != "" }, func() {
				ui.Text(a.problem).Style(s.TextColor(s.Palette.Danger), s.LineHeight(1.6))
			})

			ui.Show(func() bool { return a.stage.Get() != "" }, func() {
				ui.Text(func() string { return a.stage.Get() + "…" })
				ui.ProgressBar(-1.0).Label("Import in progress")
			}, func() {
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Button("Choose .zip…").Style(plainButton, yellowButton).OnClick(choose(false))
					ui.Button("Choose folder…").Style(plainButton).OnClick(choose(true))

					if archive != nil {
						ui.Button("Back to archive").Style(plainButton).OnClick(func() {
							a.problem.Set("")
							a.setup.Set(false)
						})
					}
				})

				ui.Text("A .zip is unzipped into "+filepath.Dir(a.path)+". Keep that folder: photos and videos are shown from it.").
					Style(small, s.LineHeight(1.6))

				if archive != nil && archive.source != "" {
					ui.Divider()
					ui.Text("Rebuild current archive").Style(s.FontWeight(s.Semibold))
					ui.Text(archive.source).Style(small)
					ui.Row().Children(func() {
						ui.Button("Rebuild archive").Style(plainButton).OnClick(func() { a.startImport(archive.source) })
					})
				}
			})
		})
	})
}

func number(n int64) string {
	digits := strconv.FormatInt(n, 10)

	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}

	return digits
}

func date(microseconds int64) string {
	if microseconds == 0 {
		return "No date"
	}

	return time.UnixMicro(microseconds).UTC().Format("Jan 2, 2006")
}
