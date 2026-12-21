package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// lyricSearchModal shares the playlist dialogs' native surface. Candidates and
// previews scroll independently, keeping the query and action buttons in view.
func (a *app) lyricSearchModal() {
	p := a.pal
	ui.Watch(a.lyricSearchOpen.Get, func(open, _ bool) {
		if !open && a.lyricSearch != nil && a.lyricSearch.open {
			a.lyricSearch.close()
			a.nowPlaying.Set(true)
		}
	})
	ui.DialogBase(a.lyricSearchOpen, func(backdrop, panel ui.Element) {
		s := a.lyricSearch
		if s == nil {
			return
		}
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.35)))
		panel.Key("lyric-search").Style(
			style.Width(760), style.Height(560), style.Padding(24), style.Radius(18), style.Gap(16),
			style.Background(p.bg), style.BorderWidth(1), style.BorderColor(p.hairline),
			style.Shadow(style.BoxShadow{Y: 24, Blur: 60, Spread: -12, Color: style.RGBA(0, 0, 0, 0.4)}),
		)
		ui.DynamicOn(s.rev.Get, func(_ int) {
			ui.Column().Style(style.Gap(4)).Children(func() {
				ui.Text(T("Search Lyrics")).Style(style.FontSize(17), style.FontWeight(700))
				if s.target != nil {
					ui.Text(s.target.Name).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true))
				}
			})
			ui.Row().Style(style.Gap(12), style.Align(style.End)).Children(func() {
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(5)).Children(func() {
					ui.Text(T("Song Title")).Style(style.FontSize(12), style.TextColor(p.muted))
					ui.TextInput(s.songInput).OnSubmit(s.submitSearch).Label(T("Song Title")).Style(style.FontSize(13)).AutoFocus()
				})
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(5)).Children(func() {
					ui.Text(T("Artist")).Style(style.FontSize(12), style.TextColor(p.muted))
					ui.TextInput(s.singerInput).OnSubmit(s.submitSearch).Label(T("Artist")).Style(style.FontSize(13))
				})
				ui.Button(T("Search")).Key("lyric-submit").Style(style.Height(32)).Disabled(func() bool {
					return strings.TrimSpace(s.songInput.Get()) == "" && strings.TrimSpace(s.singerInput.Get()) == ""
				}).OnClick(s.submitSearch)
			})
			if len(s.srcErrors) > 0 {
				for _, provider := range s.providers {
					if msg := s.srcErrors[provider.Name()]; msg != "" {
						ui.Text(Tf("%s search failed: %s", provider.Name(), msg)).Style(style.FontSize(11), style.TextColor(p.muted), style.SingleLine(true)).Tooltip(msg)
					}
				}
			}
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Gap(16), style.Align(style.Stretch)).Children(func() {
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.MinHeight(0), style.Gap(8)).Children(func() {
					ui.Text(T("Results")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.muted))
					if s.searching {
						lyricSearchMessage(p, T("Searching lyric sources…"))
						return
					}
					if s.searchErr != "" {
						lyricSearchMessage(p, s.searchErr)
						return
					}
					if len(s.candidates) == 0 {
						lyricSearchMessage(p, T("Search by song title or artist."))
						return
					}
					ui.ScrollView().Key("lyric-candidates").TrackScroll(s.scrollState).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Gap(3)).Children(func() {
						for _, cand := range s.candidates {
							key := cand.Provider + "\x00" + cand.Ref
							selected := s.selectedCandidate != nil && s.selectedCandidate.Provider == cand.Provider && s.selectedCandidate.Ref == cand.Ref
							item := ui.ButtonBase().Key(key).Style(
								style.Direction(style.Vertical), style.Padding(10, 12), style.Radius(8), style.Gap(4), style.Align(style.Stretch),
								style.Background(func() style.Color {
									if selected {
										return p.accent.Alpha(0.12)
									}
									return style.Transparent
								}),
								style.Hover(style.Background(p.hover)),
							).Label(Tf("Preview lyrics: %s", cand.Title))
							item.Children(func() {
								ui.Text(cand.Title).Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true))
								credits := cand.Artist
								if cand.Album != "" {
									credits += " · " + cand.Album
								}
								ui.Text(credits).Style(style.FontSize(11.5), style.TextColor(p.muted), style.SingleLine(true))
								ui.Row().Style(style.Gap(8)).Children(func() {
									ui.Text(cand.Provider).Style(style.FontSize(11), style.TextColor(p.muted), style.Grow(1))
									if cand.Duration > 0 {
										ui.Text(clock(cand.Duration)).Style(style.FontSize(11), style.TextColor(p.muted))
									}
								})
							})
							item.OnClick(func() { s.selectCandidate(cand) })
						}
					})
				})
				ui.Box().Style(style.Width(1), style.NoShrink(true), style.Background(p.hairline))
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.MinHeight(0), style.Gap(8)).Children(func() {
					ui.Text(T("Preview")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.muted))
					if s.previewLoading {
						lyricSearchMessage(p, T("Loading lyric preview…"))
						return
					}
					if s.previewErr != "" {
						lyricSearchMessage(p, s.previewErr)
						return
					}
					if s.previewResult == nil {
						lyricSearchMessage(p, T("Select a result to preview its lyrics."))
						return
					}
					ui.ScrollView().Key("lyric-preview").TrackScroll(s.previewState).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Gap(8)).Children(func() {
						for _, line := range s.previewLines {
							ui.Column().Style(style.Gap(3)).Children(func() {
								ui.Text(line.Text).Style(style.FontSize(13), style.LineHeight(1.4))
								if line.Translation != "" {
									ui.Text(line.Translation).Style(style.FontSize(11.5), style.TextColor(p.muted), style.LineHeight(1.4))
								}
							})
						}
					})
				})
			})
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				if s.pl.HasManualLyrics(s.target) {
					ui.Button(T("Restore Automatic Lyrics")).Key("lyric-reset").OnClick(func() {
						if err := s.resetToAuto(); err != nil {
							a.toast.Set(Tf("Couldn't restore automatic lyrics: %s", err))
						}
					})
				}
				ui.Box().Style(style.Grow(1))
				ui.Button(T("Cancel")).Key("lyric-cancel").OnClick(s.close)
				ui.PrimaryButton(T("Use These Lyrics")).Key("lyric-apply").Disabled(s.previewResult == nil || s.previewLoading).OnClick(func() {
					if err := s.applyChosen(); err != nil {
						a.toast.Set(Tf("Couldn't apply lyrics: %s", err))
					} else {
						a.toast.Set(T("Selected lyrics applied."))
					}
				})
			})
		})
	})
}

func lyricSearchMessage(p palette, text string) {
	ui.Box().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Center), style.Justify(style.Center), style.Padding(12)).Children(func() {
		ui.Text(text).Style(style.FontSize(13), style.TextColor(p.muted), style.TextAlign(style.Center))
	})
}
