// [INPUT]: The current track, original timed lyrics and saved per-version offsets.
// [OUTPUT]: Immutable adjusted lyric lines, live previews and saved timing changes.
// [POS]: The player's shared lyric timing model, separate from audio and lyric choices.
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md

package player

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"time"

	"mygo-music/internal/lyrics"
)

// MaxLyricOffset is the furthest lyrics can move earlier or later.
const MaxLyricOffset = 10 * time.Second

var (
	ErrStaleLyrics      = errors.New("lyrics: target lyrics are no longer current")
	ErrLyricOffsetRange = errors.New("lyrics: timing adjustment must be within ten seconds")
)

// LyricOffsetStore keeps timing adjustments apart from lyric choices and caches.
// The player reads and writes it only on the main thread; Get reads memory.
// Zero removes the adjustment for that lyric version.
type LyricOffsetStore interface {
	Get(string) (time.Duration, bool)
	Set(string, time.Duration) error
	Delete(string) error
}

type lyricTiming struct {
	original []lyrics.Line
	key      string
	offset   time.Duration
	saved    time.Duration
	// savedKnown distinguishes a confirmed value from a failed or missing read.
	savedKnown bool
	store      LyricOffsetStore
	offsets    map[string]time.Duration
}

// SetLyricOffsetStore restores the current version's saved timing, if loaded.
func (p *Player) SetLyricOffsetStore(store LyricOffsetStore) {
	p.timing.store = store
	p.timing.saved, p.timing.savedKnown = p.savedLyricOffset(p.timing.key)
	p.applyLyricOffset(p.timing.saved)
}

// LyricOffsetKey identifies the track and its unshifted timed lyric version.
// It is empty with no timed lyrics, or while a podcast episode is current.
func (p *Player) LyricOffsetKey() string { return p.timing.key }

// LyricOffset is how far the lyrics move: positive later, negative earlier.
func (p *Player) LyricOffset() time.Duration { return p.timing.offset }

func (p *Player) lyricOffsetTarget(key string, offset time.Duration) error {
	if key == "" || key != p.timing.key {
		return ErrStaleLyrics
	}
	if offset < -MaxLyricOffset || offset > MaxLyricOffset {
		return ErrLyricOffsetRange
	}
	return nil
}

// PreviewLyricOffset adjusts the current lyrics live without saving anything.
func (p *Player) PreviewLyricOffset(key string, offset time.Duration) error {
	if err := p.lyricOffsetTarget(key, offset); err != nil {
		return err
	}
	p.applyLyricOffset(offset.Truncate(time.Millisecond))
	return nil
}

// SetLyricOffset saves and applies the adjustment for the current version only.
// A failed save restores its last saved timing, including after a live preview.
func (p *Player) SetLyricOffset(key string, offset time.Duration) error {
	if err := p.lyricOffsetTarget(key, offset); err != nil {
		return err
	}
	offset = offset.Truncate(time.Millisecond)
	if p.timing.savedKnown && offset == p.timing.saved {
		p.applyLyricOffset(offset)
		return nil
	}
	if p.timing.store != nil {
		var err error
		if offset == 0 {
			err = p.timing.store.Delete(key)
		} else {
			err = p.timing.store.Set(key, offset)
		}
		if err != nil {
			p.applyLyricOffset(p.timing.saved)
			return err
		}
	} else if offset == 0 {
		delete(p.timing.offsets, key)
	} else {
		if p.timing.offsets == nil {
			p.timing.offsets = make(map[string]time.Duration)
		}
		p.timing.offsets[key] = offset
	}
	p.timing.saved, p.timing.savedKnown = offset, true
	p.applyLyricOffset(offset)
	return nil
}

func (p *Player) savedLyricOffset(key string) (time.Duration, bool) {
	if key == "" {
		return 0, false
	}
	offset := p.timing.offsets[key]
	if p.timing.store != nil {
		var ok bool
		offset, ok = p.timing.store.Get(key)
		if !ok {
			return 0, false
		}
	}
	if offset < -MaxLyricOffset || offset > MaxLyricOffset {
		return 0, false
	}
	return offset.Truncate(time.Millisecond), true
}

// replaceLyrics owns the original parsed lines and builds the shifted view once.
// Readers share these immutable slices until the lyrics or timing change.
func (p *Player) replaceLyrics(lines []lyrics.Line, loaded, catalogue bool) {
	p.timing.original = lines
	p.timing.key = ""
	if loaded && len(lines) > 0 && p.track != nil && p.track.ShowID == "" {
		p.timing.key = lyricTimingKey(TrackKey(p.track), lines)
	}
	p.timing.saved, p.timing.savedKnown = p.savedLyricOffset(p.timing.key)
	p.timing.offset = p.timing.saved
	p.lyrics = shiftedLyrics(lines, p.timing.offset)
	p.lyricsLoaded, p.lyricsCatalogue = loaded, catalogue
}

func (p *Player) applyLyricOffset(offset time.Duration) {
	if p.timing.offset == offset {
		return
	}
	p.timing.offset = offset
	p.lyrics = shiftedLyrics(p.timing.original, offset)
	p.stateChanged()
}

func shiftedLyrics(original []lyrics.Line, offset time.Duration) []lyrics.Line {
	if offset == 0 || len(original) == 0 {
		return original
	}
	lines := make([]lyrics.Line, len(original))
	wordCount := 0
	for _, line := range original {
		wordCount += len(line.Words)
	}
	words := make([]lyrics.Word, wordCount)
	at := 0
	for i, line := range original {
		line.At += offset
		line.End += offset
		if n := len(line.Words); n > 0 {
			shifted := words[at : at+n : at+n]
			for j, word := range line.Words {
				word.Start += offset
				word.End += offset
				shifted[j] = word
			}
			line.Words = shifted
			at += n
		}
		lines[i] = line
	}
	return lines
}

// Length-prefixed text and fixed-width times keep the fingerprint independent
// of separators in names, and of any timing preview already shown.
func lyricTimingKey(trackKey string, lines []lyrics.Line) string {
	h := sha256.New()
	var buf [8]byte
	number := func(n uint64) {
		binary.LittleEndian.PutUint64(buf[:], n)
		h.Write(buf[:])
	}
	text := func(s string) {
		number(uint64(len(s)))
		io.WriteString(h, s)
	}
	text("mygo-music lyric timing v1")
	text(trackKey)
	number(uint64(len(lines)))
	for _, line := range lines {
		text(line.Text)
		text(line.Translation)
		number(uint64(line.At))
		number(uint64(line.End))
		number(uint64(len(line.Words)))
		for _, word := range line.Words {
			text(word.Text)
			number(uint64(word.Start))
			number(uint64(word.End))
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}
