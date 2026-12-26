package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

func (a *app) canOfferLyricFallback(tr *music.Track) bool {
	if a.lyricOfferDone.Get() {
		return false
	}
	a.settingsRev.Get()
	if a.settings.LyricFallback || a.settings.LyricConfig.Normalized().Sources == [3]string{} {
		return false
	}
	current := a.ps.track.Get()
	if !sameTrack(tr, current) || !player.CanLookupLyrics(current) || current.ID == "" {
		return false
	}
	if a.ps.loading.Get() || a.ps.err.Get() != "" || (!a.ps.playing.Get() && !a.ps.ready.Get()) {
		return false
	}
	a.ps.lyricsRev.Get()
	lines, loaded := a.pl.Lyrics()
	return loaded && len(lines) == 0
}

func (a *app) answerLyricOffer(tr *music.Track, enable bool) {
	// A click can be committed after the song or its lyrics have changed.
	if a.pl.Current() != tr || !a.canOfferLyricFallback(tr) {
		return
	}
	a.lyricOfferDone.Set(true)
	if enable {
		a.setLyricFallback(true)
	}
}

func (a *app) lyricEmptyState(tr *music.Track, offer func() bool, size float32, weight int) {
	ui.DynamicOn(offer, func(show bool) {
		if !show {
			ui.Text(T("No lyrics. Enjoy the music.")).Style(style.FontSize(size), style.FontWeight(weight), style.TextColor(white.Alpha(0.4)))
			return
		}
		ui.Column().Key("lyric-offer").Style(
			style.Width(style.Percent(100)), style.MaxWidth(360), style.Padding(0, 8), style.Align(style.Stretch), style.Gap(12),
		).Children(func() {
			ui.Text(T("Look for synced lyrics?")).Style(
				style.FontSize(22), style.FontWeight(700), style.TextColor(white), style.TextAlign(style.Center),
			)
			ui.Text(T("When synced lyrics are missing, Versebay sends song details to other music services to look for a match.")).Style(
				style.FontSize(14), style.LineHeight(1.5), style.TextColor(white.Alpha(0.82)), style.TextAlign(style.Center),
			)
			ui.Row().Style(style.Justify(style.Center), style.Wrap(true), style.Gap(8), style.Margin(4, 0, 0, 0)).Children(func() {
				enable := T("Enable Cross-Source Lyrics")
				pillButton(nil, enable, white, black).Label(enable).Style(style.Height(44)).OnClick(func() {
					a.answerLyricOffer(tr, true)
				})
				dismiss := T("Not Now")
				pillButton(nil, dismiss, white.Alpha(0.14), white).Label(dismiss).Style(style.Height(44)).OnClick(func() {
					a.answerLyricOffer(tr, false)
				})
			})
		})
	})
}
