package player

import (
	"time"

	"github.com/egoist/mygo/audio"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

// These set a player up as it would be after loading, without loading
// anything, for the tests of the views that show it.

// Cue makes tracks the queue, in order, with the first current.
func (p *Player) Cue(tracks []music.Track) {
	if p.lyricsStop != nil {
		p.lyricsStop()
		p.lyricsStop = nil
	}
	p.manual.active = ""
	p.replaceLyrics(nil, false, false)
	p.queue = tracks
	p.order = make([]int, len(tracks))
	for i := range p.order {
		p.order[i] = i
	}
	p.at = 0
	p.track = &p.queue[0]
	p.stateChanged()
}

// SetLyrics gives the current track lines, as loaded, and drops a lookup still
// on its way: the injected lines are the ones to show. They aren't a
// catalogue's, so turning the fallback off keeps them.
func (p *Player) SetLyrics(lines []lyrics.Line) {
	if p.lyricsStop != nil {
		p.lyricsStop()
		p.lyricsStop = nil
	}
	p.manual.active = ""
	p.replaceLyrics(lines, true, false)
	p.stateChanged()
}

// Hold makes the player play at pos with nothing to play: its position
// stays there.
func (p *Player) Hold(pos time.Duration) {
	p.pending = pos
	p.playing = true
	p.posGen++
	p.stateChanged()
}

// Attach makes out the current track's audio, playing.
func (p *Player) Attach(out *audio.Player) {
	p.out = out
	p.playing = true
	p.stateChanged()
}

// SetStream makes st what the current track streams.
func (p *Player) SetStream(st *music.Stream) {
	p.info = st
	p.stateChanged()
}
