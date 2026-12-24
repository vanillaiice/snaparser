package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type field struct{ name, value string }

type fieldGroup struct {
	title  string
	fields []field
}

func accountView(archive *archive) {
	ui.Column().Style(panel, s.Margin(12, 16, 16, 16)).Selectable().Children(func() {
		ui.Column().Style(feedHeading, s.Gap(5)).Children(func() {
			ui.Text("Account").Style(s.FontSize(16), s.FontWeight(s.Semibold))
			ui.Text("Account, device and profile information from your export.").Style(s.FontSize(12), s.TextColor(muted))
		})

		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(20, 24), s.Gap(20)).Children(func() {
			groups := accountGroups(archive)

			if len(groups) == 0 {
				ui.Text("Account and profile information has not been imported.").Style(s.TextColor(muted))
			}

			for i := 0; i < len(groups); i += 2 {
				ui.Row().Style(s.Gap(20), s.Align(s.Stretch), s.NoShrink(true)).Children(func() {
					groupCard(groups[i])

					if i+1 < len(groups) {
						groupCard(groups[i+1])
					} else {
						ui.Spacer()
					}
				})
			}

			if account := archive.account; account != nil {
				var devices, logins [][]string

				for _, d := range account.DeviceHistory {
					devices = append(devices, []string{d.Make, d.Model, d.StartTime, d.DeviceType})
				}

				for _, l := range account.LoginHistory {
					logins = append(logins, []string{l.Created, l.IP, l.Country, l.Status, l.Device})
				}

				tableCard("Device history", []string{"Make", "Model", "Start time", "Type"}, devices)
				tableCard("Login history", []string{"Date", "IP", "Country", "Status", "Device"}, logins)
			}

			profileLists(archive)

			var changes [][]string

			for _, c := range archive.changes {
				changes = append(changes, []string{label(c.Kind), c.Date, c.Value, c.Status})
			}

			tableCard("Account history", []string{"Event", "Date", "Value", "Status"}, changes)
		})
	})
}

func accountGroups(archive *archive) []fieldGroup {
	var groups []fieldGroup

	if account := archive.account; account != nil {
		a, d := account.BasicInformation, account.DeviceInformation

		groups = append(groups,
			fieldGroup{"Account details", []field{
				{"Username", a.Username}, {"Name", a.Name}, {"Created", a.CreationDate},
				{"Registration IP", a.RegistrationIP}, {"Country", a.Country}, {"Last active", a.LastActive},
			}},
			fieldGroup{"Device", []field{
				{"Make", d.Make}, {"Model ID", d.ModelID}, {"Model", d.ModelName}, {"Language", d.Language},
				{"Operating system", d.OSType}, {"OS version", d.OSVersion}, {"Connection", d.ConnectionType},
			}},
		)
	}

	if archive.snapProfile != nil {
		p := archive.snapProfile.Profile

		groups = append(groups, fieldGroup{"Public profile", []field{
			{"Title", p.ProfileTitle}, {"Created", p.Created}, {"Location", p.Location},
			{"Website", p.ProfileWebsite}, {"Profile photo", p.ProfilePhoto}, {"Hero image", p.HeroImage},
		}})
	}

	if profile := archive.userProfile; profile != nil {
		a, d := profile.AppProfile, profile.Demographics

		groups = append(groups, fieldGroup{"App profile and demographics", []field{
			{"Country", a.Country}, {"Created", a.CreationTime}, {"Account creation country", a.AccountCreationCountry},
			{"Platform version", a.PlatformVersion}, {"Language", a.InAppLanguage}, {"Age cohort", d.CohortAge},
			{"Advertising demographic", d.DerivedAdDemographic}, {"Mobile advertising ID", profile.MobileAdID},
		}})
	}

	return groups
}

func groupCard(group fieldGroup) {
	ui.Column().Style(card, s.Grow(1), s.MinWidth(0)).Children(func() {
		ui.Row().Style(cardHeader).Children(func() { ui.Text(group.title).Style(s.FontWeight(s.Semibold)) })

		ui.Column().Style(s.Padding(12, 20)).Children(func() {
			for i, f := range group.fields {
				if i > 0 {
					ui.Box().Style(s.Height(1), s.Background(line))
				}

				fieldRow(f)
			}
		})
	})
}

func fieldRow(f field) {
	ui.Row().Style(s.Gap(20), s.MinHeight(40), s.Padding(8, 0), s.FontSize(13), s.Align(s.Start)).Children(func() {
		ui.Text(f.name).Style(s.Grow(2), s.MinWidth(0), s.TextColor(muted))
		ui.Text(first(f.value, "—")).Style(s.Grow(3), s.MinWidth(0))
	})
}

func cardTitle(title string, count int) {
	ui.Text(title).Style(s.FontWeight(s.Semibold), s.Grow(1))
	ui.Text(number(int64(count)) + " entries").Style(small)
}

// tableCard shows a few rows whole, and scrolls more.
func tableCard(title string, headers []string, rows [][]string) {
	if len(rows) == 0 {
		return
	}

	const rowHeight = 40

	columns := make([]ui.TableColumn, len(headers))

	for i, header := range headers {
		columns[i] = ui.TableColumn{Title: header, MinWidth: 100}

		if header == "Date" || header == "Start time" {
			columns[i].Width = 190
		}
	}

	indexes := make([]int, len(rows))

	for i := range indexes {
		indexes[i] = i
	}

	ui.Column().Style(card).Children(func() {
		ui.Row().Style(cardHeader).Children(func() { cardTitle(title, len(rows)) })

		ui.Table(indexes, func(i int) int { return i }, columns, func(i, column int) {
			plainCell(rows[i][column])
		}).RowHeight(rowHeight).HeaderCell(blueHeader).Label(title).Scrollbars(rowHeight*len(rows)+34 > 360).Style(s.Height(min(360, rowHeight*len(rows)+34)), s.FontSize(13), s.Background(background))
	})
}

func profileLists(archive *archive) {
	profile := archive.userProfile
	if profile == nil {
		return
	}

	var engagement, channels, ads []field

	for _, e := range profile.Engagement {
		engagement = append(engagement, field{e.Event, fmt.Sprint(e.Occurrences)})
	}

	for _, c := range profile.DiscoverChannelsViewed {
		channels = append(channels, field{name: c.ChannelName})
	}

	for _, a := range profile.AdsYouInteractedWith {
		ads = append(ads, field{a.AdvertiserName, a.Date})
	}

	disclosure("Engagement", engagement)
	disclosure("Discover channels viewed", channels)
	disclosure("Ads interacted with", ads)
	disclosure("Time spent on app", names(profile.BreakdownOfTimeSpentOnApp))
	disclosure("Content categories", names(profile.ContentCategories))
	disclosure("Web interactions", names(profile.Interactions.WebInteractions))
	disclosure("App interactions", names(profile.Interactions.AppInteractions))
}

func names(values []string) []field {
	var fields []field

	for _, v := range values {
		fields = append(fields, field{name: v})
	}

	return fields
}

func disclosure(title string, fields []field) {
	if len(fields) == 0 {
		return
	}

	const rowHeight = 36

	indexes := make([]int, len(fields))

	for i := range indexes {
		indexes[i] = i
	}

	open := ui.NewSignal(false)

	ui.Column().Style(card).Children(func() {
		parts := ui.CollapsibleBase(open)

		parts.Trigger.Label(title).Style(cardHeader, s.Direction(s.Horizontal), s.Align(s.Center), s.Cursor(s.CursorPointer)).Children(func() {
			cardTitle(title, len(fields))
			ui.Text(func() string {
				if open.Get() {
					return "−"
				}

				return "+"
			}).Style(s.FontSize(20), s.TextColor(accent), s.Width(16), s.TextAlign(s.Center))
		})

		parts.Panel(func(ui.Element) {
			ui.List(indexes, func(i int) int { return i }, func(i int, _ ui.ListRow) {
				ui.Row().Style(s.Gap(20), s.Height(rowHeight), s.Padding(0, 20), s.FontSize(13)).Children(func() {
					ui.Text(fields[i].name).Style(s.SingleLine(true), s.Grow(1)).TooltipTruncated()
					ui.Text(fields[i].value).Style(s.TextColor(muted))
				})
			}).RowHeight(rowHeight).Label(title).Style(s.Height(min(280, rowHeight*len(fields))))
		})
	})
}
