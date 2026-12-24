package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
	_ "golang.org/x/image/webp" // Snapchat stickers.
)

const mediaWidth, mediaHeight = 320, 240

var (
	mediaBox = s.Of(s.Width(mediaWidth), s.Height(mediaHeight), s.MaxWidth(s.Fill), s.Radius(8), s.Overflow(s.Clip),
		s.Background(background), s.Align(s.Center), s.Justify(s.Center))
	fillBox = s.Of(s.Width(s.Fill), s.Height(s.Fill))
)

// pictures keeps the thumbnails shown last, so scrolling back is immediate.
var pictures = struct {
	sync.Mutex
	byPath map[string]*ui.Bitmap
	order  []string
}{byPath: make(map[string]*ui.Bitmap)}

func loadPicture(ctx context.Context, path string) (*ui.Bitmap, error) {
	pictures.Lock()
	bitmap := pictures.byPath[path]
	pictures.Unlock()

	if bitmap != nil {
		return bitmap, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Twice the box, for sharp pictures on HiDPI screens.
	bitmap, err = ui.DecodeBitmapScaled(data, 2*mediaWidth)
	if err != nil {
		return nil, err
	}

	pictures.Lock()
	defer pictures.Unlock()

	if pictures.byPath[path] == nil {
		pictures.byPath[path] = bitmap
		pictures.order = append(pictures.order, path)
	}

	if len(pictures.order) > 64 {
		delete(pictures.byPath, pictures.order[0])
		pictures.order = pictures.order[1:]
	}

	return bitmap, nil
}

// attachmentView shows one attachment. Its size never depends on the file, so
// rows keep their height while media loads.
func (a *app) attachmentView(item attachment) {
	open := func() { a.open(item) }

	ui.Column().Style(s.Gap(5), s.Align(s.Start), s.MaxWidth(s.Fill)).Children(func() {
		switch item.kind {
		case "image":
			ui.Box().Style(mediaBox, s.Cursor(s.CursorPointer)).OnClick(open).Label("Open picture").Children(func() {
				ui.Errored(func(error, func()) {
					ui.Text("Preview unavailable").Style(small)
				}, func() {
					ui.Loading(func() {}, func() {
						picture := ui.NewAsync(nil, func(ctx context.Context, _ struct{}) (*ui.Bitmap, error) {
							return loadPicture(ctx, item.path)
						})

						ui.Image(func() ui.ImageSource { return picture.Get() }).Fit(ui.Contain).Style(fillBox)
					})
				})
			})

		case "video":
			videoView(item.path)

		case "audio":
			ui.Button("▶  Play voice note").Style(plainButton).OnClick(open)

			return
		}

		label := "Open attachment"

		if item.kind == "file" {
			label = "Show file in folder"
		}

		ui.Text(label).Style(textLink).OnClick(open)
	})
}

// videoView opens the video only once asked to, and closes it with its row.
func videoView(path string) {
	player := ui.NewSignal[*ui.VideoPlayer](nil)
	problem := ui.NewSignal("")

	ui.OnCleanup(func() {
		if p := player.Peek(); p != nil {
			p.Close()
		}
	})

	ui.Show(func() bool { return player.Get() != nil }, func() {
		p := player.Peek()

		ui.Box().Style(mediaBox).Children(func() {
			ui.Video(p).Fit(ui.Contain).Label("Video").Style(fillBox)
			ui.Text(func() string {
				if err := p.Err(); err != nil {
					return err.Error()
				}

				return ""
			}).Style(small, s.Position(s.Absolute), s.Padding(12))
		})

		ui.Row().Style(s.Width(mediaWidth), s.MaxWidth(s.Fill), s.Gap(8)).Children(func() {
			ui.Button(func() string {
				if p.IsPlaying() {
					return "Pause"
				}

				return "Play"
			}).Style(plainButton, s.Width(64)).OnClick(func() {
				if p.Playing() {
					p.Pause()
				} else {
					p.Play()
				}
			})

			seek := ui.NewSignal(0.0)

			ui.Watch(func() float64 { return p.Position().Seconds() }, func(v, _ float64) { seek.Set(v) })
			ui.Watch(seek.Get, func(v, _ float64) {
				if d := v - p.Position().Seconds(); d > 0.3 || d < -0.3 {
					p.Seek(time.Duration(v * float64(time.Second)))
				}
			})
			ui.Dynamic(func() {
				ui.Slider(seek, 0, max(p.Duration().Seconds(), 0.001)).Label("Position").Style(s.Grow(1), s.MinWidth(0))
			})
			ui.Text(func() string { return duration(p.Position()) + " / " + duration(p.Duration()) }).
				Style(small, s.FontFeatures("tnum"), s.NoWrap(true))
		})
	}, func() {
		ui.Box().Style(mediaBox).Children(func() {
			ui.Button("▶  Play video").Style(plainButton).OnClick(func() {
				p, err := video.Open(path)
				if err != nil {
					problem.Set("Could not play this video: " + err.Error())

					return
				}

				player.Set(p)
			})
			ui.Text(problem).Style(small, s.Padding(8))
		})
	})
}

func duration(d time.Duration) string {
	seconds := int(d.Round(time.Second) / time.Second)

	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

// open shows an attachment in its default app. Other files are only shown in
// their folder: they came from other people and could be programs.
func (a *app) open(item attachment) {
	c := ui.Current()

	go func() {
		show := a.openFile

		if item.kind == "file" {
			show = a.showFile
		}

		if err := show(item.path); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				err = errors.New("the file is missing")
			}

			c.Post(func() { c.Toast("Could not open the attachment: " + err.Error()) })
		}
	}()
}
