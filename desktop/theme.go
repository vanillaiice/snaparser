package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The WebUI's palette (frontend/assets/app.css), as light and dark pairs.
var (
	background   = pair("#ffffff", "#12161c")
	blue         = pair("#e8f3ff", "#172c43")
	blueBorder   = pair("#c9ddf1", "#2a4561")
	yellow       = pair("#ffedb0", "#3d3219")
	yellowBorder = pair("#e0cc8d", "#65532a")
	text         = pair("#1a2d40", "#e7edf4")
	muted        = pair("#576a7e", "#a7b4c3")
	line         = pair("#dce5ed", "#2b3541")
	accent       = pair("#254d73", "#a8c8e8")
	shadow       = pair("#1a2d400d", "#00000033")
)

func pair(light, dark string) s.Color { return s.LightDark(s.Hex(light), s.Hex(dark)) }

var lightTheme, darkTheme = brand(ui.LightTheme(), false), brand(ui.DarkTheme(), true)

// brand gives the built-in widgets the same palette.
func brand(base *ui.Theme, dark bool) *ui.Theme {
	pick := func(light, dark_ string) s.Color {
		if dark {
			return s.Hex(dark_)
		}

		return s.Hex(light)
	}

	t := *base

	t.Background = pick("#ffffff", "#12161c")
	t.Surface = pick("#ffffff", "#12161c")
	t.SurfaceHover = pick("#e8f3ff", "#172c43")
	t.SurfacePressed = pick("#c9ddf1", "#2a4561")
	t.Border = pick("#dce5ed", "#2b3541")
	t.Text = pick("#1a2d40", "#e7edf4")
	t.TextMuted = pick("#576a7e", "#a7b4c3")
	t.Accent = pick("#254d73", "#a8c8e8")
	t.AccentHover = t.Accent
	t.AccentPressed = t.Accent
	t.AccentText = t.Background
	t.Focus = t.Accent
	t.Radius = 7

	return &t
}

var (
	page   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(background), s.TextColor(text), s.FontSize(14))
	topbar = s.Of(s.Height(54), s.NoShrink(true), s.Padding(0, 24), s.Gap(14), s.BorderWidth(0, 0, 1, 0), s.BorderColor(line))
	brandS = s.Of(s.FontSize(18), s.FontWeight(s.Bold), s.LetterSpacing(-0.4), s.TextColor(accent), s.NoWrap(true))

	searchBox = s.Of(s.Margin(12, 16), s.Padding(2, 14), s.MinHeight(44), s.NoShrink(true), s.Gap(12), s.Radius(10),
		s.BorderWidth(1), s.BorderColor(line), s.Background(background),
		s.FocusWithin(s.BorderColor(accent), s.Shadow(s.BoxShadow{Spread: 3, Color: blue})))
	searchInput = s.Of(s.Grow(1), s.MinWidth(0), s.BorderWidth(0), s.Background(s.Transparent), s.FontSize(13), s.Padding(7, 0))

	panel = s.Of(s.Grow(1), s.MinHeight(0), s.Margin(0, 16, 16, 16), s.Align(s.Stretch), s.Radius(14),
		s.BorderWidth(1), s.BorderColor(line), s.Overflow(s.Clip), s.Background(background),
		s.Shadow(s.BoxShadow{Y: 3, Blur: 12, Color: shadow}))

	sidebar     = s.Of(s.Width(260), s.NoShrink(true), s.MinHeight(0), s.Background(blue), s.BorderWidth(0, 1, 0, 0), s.BorderColor(line))
	paneHeading = s.Of(s.Padding(20, 20, 13, 20), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(accent))
	badge       = s.Of(s.FontSize(10), s.FontFeatures("tnum"), s.TextColor(accent), s.Background(blue), s.Padding(2, 7), s.Radius(12))

	feedPane    = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Background(background))
	feedHeading = s.Of(s.Padding(17, 28), s.MinHeight(62), s.NoShrink(true), s.Gap(20), s.BorderWidth(0, 0, 1, 0), s.BorderColor(line))
	feedFooter  = s.Of(s.Padding(11, 24), s.NoShrink(true), s.Justify(s.End), s.MinHeight(55), s.BorderWidth(1, 0, 0, 0), s.BorderColor(line))

	incoming = s.Of(s.Padding(10, 14), s.MaxWidth(s.Fill), s.BorderWidth(1), s.BorderColor(yellowBorder), s.Background(yellow), s.Radius(15, 15, 15, 4))
	outgoing = s.Of(incoming, s.BorderColor(blueBorder), s.Background(blue), s.Radius(15, 15, 4, 15))

	dayPill = s.Of(s.Padding(5, 12), s.Radius(20), s.BorderWidth(1), s.BorderColor(line), s.Background(background),
		s.FontSize(10), s.FontWeight(s.Medium), s.FontFeatures("tnum"), s.TextColor(muted))

	plainButton = s.Of(s.Padding(7, 11), s.MinHeight(32), s.Radius(7), s.BorderWidth(1), s.BorderColor(line),
		s.Background(background), s.FontSize(12), s.TextColor(text), s.Hover(s.Background(blue)))
	yellowButton = s.Of(s.Background(yellow), s.BorderColor(yellowBorder), s.Hover(s.Background(yellowBorder)))
	tab          = s.Of(s.Padding(9, 14), s.Radius(8), s.FontSize(13), s.TextColor(muted), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(blue)), s.Checked(s.Background(yellow), s.TextColor(text), s.FontWeight(s.Semibold)))
	setupPanel = s.Of(s.Width(s.Fill), s.MaxWidth(640), s.Padding(28), s.Gap(16), s.Radius(14), s.BorderWidth(1),
		s.BorderColor(line), s.Background(background), s.Shadow(s.BoxShadow{Y: 3, Blur: 12, Color: shadow}))
	card       = s.Of(s.Radius(10), s.BorderWidth(1), s.BorderColor(line), s.Overflow(s.Clip), s.NoShrink(true))
	cardHeader = s.Of(s.MinHeight(56), s.Padding(16, 20), s.Gap(16), s.Background(blue), s.NoShrink(true))

	textLink = s.Of(s.FontSize(11), s.TextColor(accent), s.Cursor(s.CursorPointer), s.Hover(s.Underline(true)))
	small    = s.Of(s.FontSize(11), s.TextColor(muted))
)
