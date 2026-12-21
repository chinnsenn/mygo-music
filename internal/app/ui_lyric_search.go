package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// lyricSearchModal shares the playlist dialogs' native surface. Candidates and
// previews scroll independently, keeping the query and action buttons in view.
func (a *app) lyricSearchModal(c *ui.Context) {
	s := a.lyricSearch
	if s == nil {
		return
	}
	p := a.pal
	w, h := c.Size()
	ui.DialogBase(c.Key("lyric-search"), &s.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.Width(min(float32(760), w-48)).Height(min(float32(560), h-64)).Padding(24).Radius(18).Gap(16).
			Background(p.bg).Border(1, p.hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4))
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, T("Search Lyrics")).FontSize(17).FontWeight(700)
			if s.target != nil {
				ui.Text(c, s.target.Name).FontSize(12).TextColor(p.muted).SingleLine()
			}
		})
		ui.Row(c).Gap(12).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(5).Children(func() {
				ui.Text(c, T("Song Title")).FontSize(12).TextColor(p.muted)
				ui.TextInput(c.Key("lyric-title"), &s.song).Label(T("Song Title")).FontSize(13).AutoFocus().OnSubmit(s.submitSearch)
			})
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(5).Children(func() {
				ui.Text(c, T("Artist")).FontSize(12).TextColor(p.muted)
				ui.TextInput(c.Key("lyric-artist"), &s.singer).Label(T("Artist")).FontSize(13).OnSubmit(s.submitSearch)
			})
			ui.Button(c.Key("lyric-submit"), T("Search")).Height(32).Disabled(strings.TrimSpace(s.song) == "" && strings.TrimSpace(s.singer) == "").OnClick(s.submitSearch)
		})
		if len(s.srcErrors) > 0 {
			for _, provider := range s.providers {
				if msg := s.srcErrors[provider.Name()]; msg != "" {
					ui.Text(c, Tf("%s search failed: %s", provider.Name(), msg)).FontSize(11).TextColor(p.muted).SingleLine().Tooltip(msg)
				}
			}
		}
		ui.Row(c).Grow(1).Basis(0).MinHeight(0).Gap(16).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).MinHeight(0).Gap(8).Children(func() {
				ui.Text(c, T("Results")).FontSize(12).FontWeight(600).TextColor(p.muted)
				if s.searching {
					lyricSearchMessage(c, p, T("Searching lyric sources…"))
					return
				}
				if s.searchErr != "" {
					lyricSearchMessage(c, p, s.searchErr)
					return
				}
				if len(s.candidates) == 0 {
					lyricSearchMessage(c, p, T("Search by song title or artist."))
					return
				}
				ui.Scroll(c.Key("lyric-candidates")).Grow(1).Basis(0).MinHeight(0).TrackScroll(&s.scrollState).Gap(3).Children(func() {
					for _, cand := range s.candidates {
						key := cand.Provider + "\x00" + cand.Ref
						selected := s.selectedCandidate != nil && s.selectedCandidate.Provider == cand.Provider && s.selectedCandidate.Ref == cand.Ref
						item := ui.ButtonBase(c.Key(key)).Column().Padding(10, 12).Radius(8).Gap(4).AlignItems(ui.Stretch).Label(Tf("Preview lyrics: %s", cand.Title))
						if selected {
							item.Background(p.accent.Alpha(0.12))
						} else if item.Hovered() {
							item.Background(p.hover)
						}
						item.Children(func() {
							ui.Text(c, cand.Title).FontSize(13).FontWeight(500).SingleLine()
							credits := cand.Artist
							if cand.Album != "" {
								credits += " · " + cand.Album
							}
							ui.Text(c, credits).FontSize(11.5).TextColor(p.muted).SingleLine()
							ui.Row(c).Gap(8).Children(func() {
								ui.Text(c, cand.Provider).FontSize(11).TextColor(p.muted).Grow(1)
								if cand.Duration > 0 {
									ui.Text(c, clock(cand.Duration)).FontSize(11).TextColor(p.muted)
								}
							})
						})
						item.OnClick(func() { s.selectCandidate(cand) })
					}
				})
			})
			ui.Box(c).Width(1).Shrink(0).Background(p.hairline)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).MinHeight(0).Gap(8).Children(func() {
				ui.Text(c, T("Preview")).FontSize(12).FontWeight(600).TextColor(p.muted)
				if s.previewLoading {
					lyricSearchMessage(c, p, T("Loading lyric preview…"))
					return
				}
				if s.previewErr != "" {
					lyricSearchMessage(c, p, s.previewErr)
					return
				}
				if s.previewResult == nil {
					lyricSearchMessage(c, p, T("Select a result to preview its lyrics."))
					return
				}
				ui.Scroll(c.Key("lyric-preview")).Grow(1).Basis(0).MinHeight(0).TrackScroll(&s.previewState).Gap(8).Children(func() {
					for _, line := range s.previewLines {
						ui.Column(c).Gap(3).Children(func() {
							ui.Text(c, line.Text).FontSize(13).LineHeight(1.4)
							if line.Translation != "" {
								ui.Text(c, line.Translation).FontSize(11.5).TextColor(p.muted).LineHeight(1.4)
							}
						})
					}
				})
			})
		})
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if s.pl.HasManualLyrics(s.target) {
				if ui.Button(c.Key("lyric-reset"), T("Restore Automatic Lyrics")).Clicked() {
					if err := s.resetToAuto(); err != nil {
						a.toast = Tf("Couldn't restore automatic lyrics: %s", err)
					}
				}
			}
			ui.Box(c).Grow(1)
			if ui.Button(c.Key("lyric-cancel"), T("Cancel")).Clicked() {
				s.close()
			}
			if ui.PrimaryButton(c.Key("lyric-apply"), T("Use These Lyrics")).Disabled(s.previewResult == nil || s.previewLoading).Clicked() {
				if err := s.applyChosen(); err != nil {
					a.toast = Tf("Couldn't apply lyrics: %s", err)
				} else {
					a.toast = T("Selected lyrics applied.")
				}
			}
		})
	})
	if !s.open && s.target != nil {
		s.close()
	}
}

func lyricSearchMessage(c *ui.Context, p palette, text string) {
	ui.Box(c).Grow(1).MinHeight(0).Center().Padding(12).Children(func() {
		ui.Text(c, text).FontSize(13).TextColor(p.muted).TextAlign(ui.Center)
	})
}
