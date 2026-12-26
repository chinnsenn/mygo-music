package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

// Accepting the inline offer saves the setting and refreshes the current song's lyrics without moving playback.
func TestLyricOfferAccept(t *testing.T) {
	a := lyricTestApp(t)
	a.settings.LyricFallback = false
	a.settings.LyricConfig.Sources = [3]string{"qq", "", "netease"}
	ch := make(chan func(), 1)
	a.pl = player.New(func(fn func()) { ch <- fn })
	a.pl.OnState = a.syncPlayer
	a.pl.Source = a.sourceByID
	asked := make(chan string, 1)
	fake(a).lyrics = func(id string) (*music.Lyrics, error) {
		asked <- id
		return &music.Lyrics{LRC: "[00:04.00]Found in the refreshed lyrics"}, nil
	}
	tr := song("no-lyrics", "Night Train", "Harbor Band")
	tr.Source = "fake"
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(nil)
	a.pl.Hold(12 * time.Second)
	a.nowPlaying.Set(true)
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	select {
	case id := <-asked:
		t.Fatalf("opening Now Playing started a lyric lookup for %q", id)
	default:
	}
	if err := tt.Click(T("Enable Cross-Source Lyrics")); err != nil {
		t.Fatal(err)
	}
	if got := wait(t, asked, "a lyric refresh for the current song"); got != tr.ID {
		t.Fatalf("refreshed %q instead of %q", got, tr.ID)
	}
	until(t, ch, func() bool {
		lines, loaded := a.pl.Lyrics()
		return loaded && len(lines) > 0
	})
	settled(tt)
	if got := loadSettings(); !got.LyricFallback || got.LyricConfig != a.settings.LyricConfig {
		t.Fatalf("saved settings lost the opt-in or provider preferences: %+v", got.LyricConfig)
	}
	if current := a.pl.Current(); !a.pl.Playing() || current == nil || current.ID != tr.ID || a.pl.Position() != 12*time.Second || len(a.pl.Queue()) != 1 {
		t.Fatal("enabling cross-source lyrics changed playback or the queue")
	}
	if !tt.HasText("Found in the refreshed lyrics") || a.lyricSearchOpen.Peek() {
		t.Fatal("the lyric pane did not update inline")
	}
}

// The offer takes precedence over hot comments, and declining restores a clickable comment and suppresses future offers for the session.
func TestLyricOfferDecline(t *testing.T) {
	for _, view := range []struct {
		name string
		pane int
	}{{"split", paneLyrics}, {"stage", paneStage}} {
		t.Run(view.name, func(t *testing.T) {
			a := lyricTestApp(t)
			a.settings.LyricFallback = false
			a.settings.HotComments = true
			ch := make(chan func(), 1)
			a.pl = player.New(func(fn func()) { ch <- fn })
			a.pl.OnState = a.syncPlayer
			a.pl.Source = a.sourceByID
			asked := make(chan string, 1)
			fake(a).lyrics = func(id string) (*music.Lyrics, error) {
				asked <- id
				return &music.Lyrics{LRC: "[00:04.00]Unexpected reload"}, nil
			}
			tr := song("no-lyrics", "Night Train", "Harbor Band")
			tr.Source = "fake"
			a.pl.Cue([]music.Track{tr})
			a.pl.SetLyrics(nil)
			a.pl.Hold(5 * time.Second)
			a.comments.track, a.comments.id = tr.Source+"\x00"+tr.ID, tr.ID
			a.comments.lib, a.comments.loaded = a.library, true
			a.comments.list = []music.Comment{{ID: "1", Author: "Alex", Text: "A quiet start to the evening", Likes: 25}}
			a.npPane.Set(view.pane)
			a.nowPlaying.Set(true)
			tt := ui.NewTester(a.view, 880, 580)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			settled(tt)
			if _, ok := tt.Find(T("View Comments")); ok {
				t.Fatal("a hot comment is covering the offer")
			}
			if err := tt.Click(T("Not Now")); err != nil {
				t.Fatal(err)
			}
			settled(tt)
			if err := tt.Click(T("View Comments")); err != nil || a.npPane.Peek() != paneComments {
				t.Fatalf("hot comment did not return as an action: %v", err)
			}
			tr.ID = "next-song"
			a.pl.Cue([]music.Track{tr})
			a.pl.SetLyrics(nil)
			a.npPane.Set(view.pane)
			settled(tt)
			if _, ok := tt.Find(T("Enable Cross-Source Lyrics")); ok {
				t.Fatal("declining brought back the offer on the next song")
			}
			if a.settings.LyricFallback || loadSettings().LyricFallback {
				t.Fatal("declining enabled or saved cross-source lyrics")
			}
			select {
			case id := <-asked:
				t.Fatalf("declining refreshed lyrics for %q", id)
			case <-ch:
				t.Fatal("declining posted a lyric refresh")
			default:
			}
		})
	}
}

// The inline action is scoped to the current song's definitive absence and disappears before a stale press can enable it.
func TestLyricOfferEligibility(t *testing.T) {
	a := newTestApp()
	// If a stale click ever enables the setting, the refresh stays offline.
	fake(a).lyrics = func(string) (*music.Lyrics, error) {
		return &music.Lyrics{LRC: "[00:01.00]A synced lyric"}, nil
	}
	tr := song("song", "Night Train", "Harbor Band")
	tr.Source = "fake"
	podcast := song("episode", "Night Train Podcast", "Harbor Band")
	podcast.Source, podcast.ShowID = tr.Source, "podcast"
	noTitle := song("no-title", "  ", "Harbor Band")
	noTitle.Source = tr.Source
	noArtist := song("no-artist", "Last Stop")
	noArtist.Source = tr.Source
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	action := T("Enable Cross-Source Lyrics")
	assertHidden := func(reason string, pane int) {
		t.Helper()
		settled(tt)
		if _, ok := tt.Find(T("Close")); !ok || a.npPane.Peek() != pane {
			t.Fatalf("wrong Now Playing pane with %s: %q", reason, tt.Texts())
		}
		if _, ok := tt.Find(action); ok {
			t.Fatalf("opt-in was actionable with %s", reason)
		}
	}
	// An idle open request cannot mount Now Playing without a track.
	a.nowPlaying.Set(true)
	settled(tt)
	if _, ok := tt.Find(T("Close")); ok {
		t.Fatal("Now Playing mounted without a track")
	}
	if _, ok := tt.Find(action); ok {
		t.Fatal("opt-in was actionable with an idle player")
	}
	a.nowPlaying.Set(false)
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(nil)
	settled(tt)
	if err := tt.Click(T("Open Now Playing")); err != nil {
		t.Fatal(err)
	}
	assertHidden("a queued song that has not started", paneLyrics)
	a.pl.Hold(time.Second)
	a.pl.Cue([]music.Track{tr})
	assertHidden("lyrics still loading", paneLyrics)
	a.pl.Cue([]music.Track{podcast})
	a.pl.SetLyrics(nil)
	assertHidden("a podcast", paneShow)
	a.pl.Cue([]music.Track{noTitle})
	a.pl.SetLyrics(nil)
	assertHidden("a song without a title", paneLyrics)
	a.pl.Cue([]music.Track{noArtist})
	a.pl.SetLyrics(nil)
	assertHidden("a song without an artist", paneLyrics)
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(nil)
	config := a.settings.LyricConfig
	a.settings.LyricConfig.Sources = [3]string{}
	a.changed()
	assertHidden("all providers disabled", paneLyrics)
	a.settings.LyricConfig = config
	a.changed()
	settled(tt)
	r, ok := tt.Find(action)
	if !ok {
		t.Fatal("no offer for a song with loaded and empty lyrics")
	}
	pt := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	tt.Press(pt, 0)
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(nil)
	settled(tt)
	if _, ok := tt.Find(action); !ok {
		t.Fatal("the replayed song did not get its own offer")
	}
	tt.Release(pt)
	settled(tt)
	if a.settings.LyricFallback {
		t.Fatal("a stale press enabled cross-source lyrics")
	}
	a.pl.SetLyrics([]lyrics.Line{{At: time.Second, Text: "A synced lyric"}})
	assertHidden("synced lyrics on the new play of the same song", paneLyrics)
	a.pl.SetLyrics(nil)
	settled(tt)
	if _, ok := tt.Find(action); !ok {
		t.Fatal("an unanswered offer failed to return when lyrics were absent again")
	}
}

// With MM_FRAMES set, save the Chinese offer in both Now Playing layouts at the minimum window size.
func TestLyricOfferFrames(t *testing.T) {
	dir := framesDir(t)
	language := i18n.Language()
	defer i18n.SetLanguage(language)
	i18n.SetLanguage(i18n.Chinese)
	a := newTestApp()
	tracks := framesTracks(a)
	tracks[0].Name = "夜行列车"
	tracks[0].Artists = []music.Artist{{Name: "海港乐队"}}
	a.pl.Cue(tracks)
	a.pl.SetLyrics(nil)
	a.pl.Hold(5 * time.Second)
	a.nowPlaying.Set(true)
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetDark(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.MoveTo(ui.Point{X: 440, Y: 290})
	settled(tt)
	saveFrame(t, dir, "lyric-offer-split-zh.png", tt.Image())
	a.npPane.Set(paneStage)
	settled(tt)
	saveFrame(t, dir, "lyric-offer-stage-zh.png", tt.Image())
}
