package player

import (
	"errors"
	"strconv"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/lyrics/source"
	"mygo-music/internal/music"
)

var (
	ErrStaleTrack            = errors.New("lyrics: target track is no longer current")
	ErrLyricFallbackDisabled = errors.New("lyrics: cross-source lyrics are disabled")
	ErrUnusableLyrics        = errors.New("lyrics: no usable timed lyrics")
)

// TrackKey identifies a track without confusing equal IDs from different sources.
func TrackKey(t *music.Track) string {
	if t == nil {
		return ""
	}
	return strconv.Itoa(len(t.Source)) + ":" + t.Source + t.ID
}

// LyricStore keeps explicit choices independently of automatic lookup caches.
// The player reads and writes it only on the main thread.
type LyricStore interface {
	Get(string) (source.Result, bool)
	Set(string, source.Result) error
	Delete(string) error
}

type lyricOverrides struct {
	store   LyricStore
	choices map[string]source.Result
	active  string
}

func (p *Player) SetLyricStore(store LyricStore) { p.manual.store = store }

func (p *Player) manualChoice(t *music.Track) (source.Result, bool) {
	key := TrackKey(t)
	if p.manual.store != nil {
		return p.manual.store.Get(key)
	}
	res, ok := p.manual.choices[key]
	return res, ok
}

func manualLines(res source.Result) []lyrics.Line {
	return lyrics.FromSource(&music.Lyrics{LRC: res.LRC, Translation: res.Translation})
}

func (p *Player) manualTarget(t *music.Track) error {
	if !p.lyricFallback {
		return ErrLyricFallbackDisabled
	}
	if t == nil || p.track == nil || TrackKey(t) != TrackKey(p.track) {
		return ErrStaleTrack
	}
	return nil
}

// ApplyManualLyrics saves before replacing the current lines. A failed save,
// disabled fallback or stale target cannot affect playback or lyric ownership.
func (p *Player) ApplyManualLyrics(t *music.Track, res source.Result) error {
	if err := p.manualTarget(t); err != nil {
		return err
	}
	lines := manualLines(res)
	if len(lines) == 0 {
		return ErrUnusableLyrics
	}
	key := TrackKey(t)
	if p.manual.store != nil {
		if err := p.manual.store.Set(key, res); err != nil {
			return err
		}
	} else {
		if p.manual.choices == nil {
			p.manual.choices = make(map[string]source.Result)
		}
		p.manual.choices[key] = res
	}
	p.useManualLyrics(key, lines)
	return nil
}

func (p *Player) useManualLyrics(key string, lines []lyrics.Line) {
	if p.lyricsStop != nil {
		p.lyricsStop()
		p.lyricsStop = nil
	}
	p.manual.active = key
	p.lyrics, p.lyricsLoaded, p.lyricsCatalogue = lines, true, false
	p.stateChanged()
}

// ResetManualLyrics forgets only this explicit choice and resumes source-first
// loading, without touching the queue, audio stream or position.
func (p *Player) ResetManualLyrics(t *music.Track) error {
	if err := p.manualTarget(t); err != nil {
		return err
	}
	key := TrackKey(t)
	if p.manual.store != nil {
		if err := p.manual.store.Delete(key); err != nil {
			return err
		}
	} else {
		delete(p.manual.choices, key)
	}
	p.manual.active = ""
	p.lyrics, p.lyricsLoaded, p.lyricsCatalogue = nil, false, false
	p.stateChanged()
	p.loadLyrics(p.gen, p.sourceOf(p.track), *p.track)
	return nil
}

func (p *Player) HasManualLyrics(t *music.Track) bool {
	if t == nil {
		return false
	}
	_, ok := p.manualChoice(t)
	return ok
}
