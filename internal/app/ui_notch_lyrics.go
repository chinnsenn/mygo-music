// [INPUT]: The current track, timed lyrics, playback position and notch settings.
// [OUTPUT]: A current lyric and next-line preview below the camera housing, or a current lyric in the menu bar with a preview below it.
// [POS]: The notch's lyric timeline and views, shared by both layouts.
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md

package app

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

const (
	notchCompactLyricH   = 26
	notchCompactLyricGap = 4
	notchCompactPreviewH = 22
	notchExpandedLyricH  = 56
	notchLyricPromotion  = 280 * time.Millisecond
	notchMarqueeLead     = 400 * time.Millisecond
	notchMarqueeTail     = 300 * time.Millisecond
)

type notchLyricLine struct {
	text             string
	at, end          time.Duration
	singFrom, singTo time.Duration
}

type notchLyricFrame struct {
	current, next, previous notchLyricLine
	playing                 bool
	seek                    int
	position                time.Duration // held while paused or buffering
}

func (f notchLyricFrame) previewHeight() float32 {
	if f.current.text != "" && f.next.text != "" {
		return notchCompactPreviewH
	}
	return 0
}

// notchLyricLines keeps only the sung lines and takes the marquee's span
// from word timings where the source provided them.
func notchLyricLines(raw []lyrics.Line) []notchLyricLine {
	if len(raw) == 0 {
		return nil
	}
	lines := make([]notchLyricLine, 0, len(raw))
	for _, l := range raw {
		text := strings.TrimSpace(l.Text)
		if text == "" || lyrics.IsCredit(text) {
			continue
		}
		end := l.End
		if end <= l.At {
			end = l.At + 6*time.Second
		}
		line := notchLyricLine{text: text, at: l.At, end: end, singFrom: l.At, singTo: end}
		if len(l.Words) > 0 {
			from, to := l.Words[0].Start, l.Words[0].End
			for _, word := range l.Words[1:] {
				from, to = min(from, word.Start), max(to, word.End)
			}
			from, to = max(from, l.At), min(to, end)
			if to > from {
				line.singFrom, line.singTo = from, to
			}
		}
		lines = append(lines, line)
	}
	for i := 0; i+1 < len(lines); i++ {
		l := &lines[i]
		l.end = min(l.end, lines[i+1].at)
		l.singTo = min(l.singTo, l.end)
	}
	return lines
}

// notchLyricAt returns the current sung line and the next time the layout
// changes. Hold the line through short breathers and clear it in long quiets.
func notchLyricAt(lines []notchLyricLine, pos, length time.Duration) (index int, wake time.Duration) {
	next := sort.Search(len(lines), func(i int) bool { return lines[i].at > pos })
	if next < len(lines) {
		wake = lines[next].at
	}
	if next == 0 {
		return -1, wake
	}
	end := lines[next-1].end
	following := wake
	if next == len(lines) {
		following = length
	}
	if following > 0 && following-end < quietLeast {
		end = following
	}
	if pos >= end {
		return -1, wake
	}
	return next - 1, end
}

// watchLyrics shares one line schedule between the compact and expanded
// layouts. It wakes at line boundaries and on player events. The painter
// follows the same player position while a visible lyric is moving.
func (n *notch) watchLyrics() {
	c := ui.Current()
	a, pl := n.a, n.a.pl
	frame := ui.NewSignal(notchLyricFrame{}).OwnedWrite()
	n.lyricFrame = frame
	tick := ui.NewSignal(0).OwnedWrite()
	var lines []notchLyricLine
	var lastSeek int
	lastIndex := -1

	type inputs struct {
		track              *music.Track
		lyrics, seek, tick int
		playing            bool
		length             time.Duration
	}
	ui.Watch(func() inputs {
		a.settingsRev.Get()
		if !a.settings.Notch || !a.settings.NotchLyrics {
			return inputs{}
		}
		n.rev.Get()
		if n.hello || (!n.real && !a.settings.NotchVirtual && !n.open) {
			return inputs{}
		}
		track := a.ps.track.Get()
		if track == nil || track.ShowID != "" {
			return inputs{}
		}
		return inputs{
			track:   track,
			lyrics:  a.ps.lyricsRev.Get(),
			seek:    a.ps.seekRev.Get(),
			tick:    tick.Get(),
			playing: a.ps.playing.Get() && a.ps.ready.Get() && !a.ps.loading.Get(),
			length:  a.ps.dur.Get(),
		}
	}, func(in, before inputs) {
		if in.track == nil {
			lines, lastIndex = nil, -1
			frame.Set(notchLyricFrame{})
			return
		}
		replaced := in.track != before.track || in.lyrics != before.lyrics
		if replaced {
			raw, _ := pl.Lyrics()
			lines = notchLyricLines(raw)
		}
		if len(lines) == 0 {
			lastIndex = -1
			frame.Set(notchLyricFrame{})
			return
		}
		pos, seek := pl.Position(), pl.SeekRev()
		index, wake := notchLyricAt(lines, pos, in.length)
		var out notchLyricFrame
		if index >= 0 {
			out.current, out.playing, out.seek = lines[index], in.playing, seek
			if !out.playing {
				out.position = pos
			}
			if index+1 < len(lines) {
				out.next = lines[index+1]
			}
			// The UI's seek signal also follows ordinary progress. Only the
			// player's seek generation identifies a discontinuity.
			if !replaced && seek == lastSeek && pos-out.current.at < notchLyricPromotion {
				switch {
				case index == lastIndex:
					out.previous = frame.Peek().previous
				case lastIndex >= 0 && index == lastIndex+1:
					out.previous = lines[lastIndex]
				}
			}
		}
		lastIndex, lastSeek = index, seek
		frame.Set(out)
		if in.playing && wake > pos {
			cancel := c.After(wake-pos+10*time.Millisecond, func() {
				tick.Set(tick.Peek() + 1)
			})
			ui.OnCleanup(cancel)
		}
	})
}

func (n *notch) compactLyrics(tr *music.Track, openAnim *ui.Animated) {
	ui.DynamicOn(func() bool {
		n.rev.Get()
		return n.real || n.belowMenu
	}, func(belowMenu bool) {
		row := func(fallback string) {
			inset := func() style.Length {
				n.a.settingsRev.Get()
				if !belowMenu && n.a.settings.NotchActivity {
					return style.Length(17 + max(16, n.housingHeight()-12))
				}
				return 13
			}
			band := n.housingHeight
			var top func() style.Length
			if belowMenu {
				top = func() style.Length { return style.Length(n.housingHeight() + notchCompactLyricGap) }
				band = func() float32 { return notchCompactLyricH - notchCompactLyricGap }
			} else {
				top = func() style.Length { return 0 }
			}
			box := ui.Box().Style(
				style.Position(style.Absolute), style.Left(inset), style.Right(inset), style.Top(top),
				style.Height(func() style.Length {
					return style.Length(band() + n.lyricFrame.Get().previewHeight())
				}),
				ui.LiveOpacity(func() float32 { return 1 - openAnim.Get() }),
			)
			n.drawLyrics(box, fallback, false)
			box.Children(func() {
				ui.Box().Role(ui.RoleText).Label(func() string {
					if text := n.lyricFrame.Get().current.text; text != "" {
						return text
					}
					return fallback
				}).Style(style.Position(style.Absolute), style.Top(0), style.Width(style.Fill),
					style.Height(func() style.Length { return style.Length(band()) }))
				ui.Show(func() bool { return n.lyricFrame.Get().previewHeight() > 0 }, func() {
					ui.Box().Role(ui.RoleText).Label(func() string { return n.lyricFrame.Get().next.text }).Style(
						style.Position(style.Absolute), style.Bottom(0), style.Width(style.Fill), style.Height(notchCompactPreviewH),
					)
				})
			})
		}
		if belowMenu {
			ui.Show(func() bool { return n.lyricFrame.Get().current.text != "" }, func() { row("") })
			return
		}
		row(tr.Name)
	})
}

func (n *notch) expandedLyrics(height float32) {
	box := ui.Box().Style(style.Width(style.Fill), style.Height(height), style.Shrink(0))
	n.drawLyrics(box, "", true)
	box.Children(func() {
		ui.Box().Role(ui.RoleText).Label(func() string { return n.lyricFrame.Get().current.text }).Style(
			style.Position(style.Absolute), style.Top(0), style.Width(style.Fill),
			style.Height(func() style.Length {
				if n.lyricFrame.Get().next.text != "" {
					return 24
				}
				return style.Length(height)
			}),
		)
		ui.Show(func() bool { return n.lyricFrame.Get().next.text != "" }, func() {
			ui.Box().Role(ui.RoleText).Label(func() string { return n.lyricFrame.Get().next.text }).Style(
				style.Position(style.Absolute), style.Bottom(0), style.Width(style.Fill), style.Height(20),
			)
		})
	})
}

var (
	notchLyricCompactText = style.Of(style.FontSize(13), style.FontWeight(500), style.SingleLine(true))
	notchLyricActiveText  = style.Of(style.FontSize(16), style.FontWeight(600), style.SingleLine(true))
	notchLyricFadeIn      = ui.LinearGradient{Angle: 90, From: style.RGB(0, 0, 0), To: style.Transparent}
	notchLyricFadeOut     = ui.LinearGradient{Angle: 90, From: style.Transparent, To: style.RGB(0, 0, 0)}
)

func (n *notch) drawLyrics(box ui.Element, fallback string, expanded bool) {
	font := notchLyricCompactText
	if expanded {
		font = notchLyricActiveText
	}
	ui.Effect(func() {
		n.lyricFrame.Get()
		box.Repaint()
	})
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		f := n.lyricFrame.Peek()
		if f.current.text == "" {
			if fallback != "" {
				layout := p.ShapeText(fallback, font, 0)
				paintNotchLyric(p, r, layout, r.Y+r.H/2, 0, 1)
			}
			return
		}
		pos := f.position
		if f.playing {
			pos = n.a.pl.Position()
		}
		reduce := p.Preferences().ReduceMotion
		phase := float32(1)
		if !reduce && f.previous.text != "" && pos < f.current.at+notchLyricPromotion {
			phase = ui.EaseOut(max(0, float32(pos-f.current.at)/float32(notchLyricPromotion)))
			if f.playing {
				p.AnimationFrame()
			}
		}
		center, step := r.Y+r.H/2, min(12, r.H/2)
		oldCenter, nextCenter := center, center+step
		switch {
		case expanded:
			oldCenter, nextCenter, step = r.Y+12, r.Y+34, 22
			if f.next.text != "" {
				center = oldCenter
			}
		case f.next.text != "":
			h := r.H - notchCompactPreviewH
			center = r.Y + h/2
			oldCenter, nextCenter = center, r.Y+h+notchCompactPreviewH/2
			step = nextCenter - center
		}
		p.Clip(r, 0, func() {
			if phase < 1 {
				old := p.ShapeText(f.previous.text, font, 0)
				offset := notchMarquee(p, f.previous, f.current.at, old.Width-r.W, r.W, false, reduce)
				paintNotchLyric(p, r, old, oldCenter-step*phase, offset, 1-phase)
			}
			current := p.ShapeText(f.current.text, font, 0)
			offset := notchMarquee(p, f.current, pos, current.Width-r.W, r.W, f.playing, reduce)
			paintNotchLyric(p, r, current, center+(nextCenter-center)*(1-phase), offset, 0.45+0.55*phase)
			if f.next.text != "" {
				next := p.ShapeText(f.next.text, notchLyricCompactText, 0)
				paintNotchLyric(p, r, next, nextCenter+9*(1-phase), 0, 0.45*phase)
			}
		})
	})
}

func notchMarquee(p *ui.Painter, line notchLyricLine, pos time.Duration, overflow, width float32, playing, reduce bool) float32 {
	offset, wait, moving := notchMarqueePosition(line, pos, overflow, width, playing, reduce)
	if moving {
		p.AnimationFrameRate(24)
	} else if wait > 0 {
		p.RepaintAfter(wait)
	}
	return offset
}

// notchMarqueePosition travels once across the line during its singing time.
// It asks for frames only during travel, or a wake at the next hold or page.
func notchMarqueePosition(line notchLyricLine, pos time.Duration, overflow, width float32, playing, reduce bool) (offset float32, wait time.Duration, moving bool) {
	if overflow <= 0 || width <= 0 {
		return 0, 0, false
	}
	lead, tail := notchMarqueeLead, notchMarqueeTail
	if span := line.singTo - line.singFrom; span <= lead+tail {
		lead, tail = span/3, span/3
	}
	start, end := line.singFrom+lead, line.singTo-tail
	if end <= start {
		return 0, 0, false
	}
	if pos < start {
		if playing {
			wait = start - pos
		}
		return 0, wait, false
	}
	if pos >= end {
		return overflow, 0, false
	}
	progress := float64(pos-start) / float64(end-start)
	if reduce {
		steps := int(math.Ceil(float64(overflow) / (float64(width) * 0.82)))
		// The opening page, each intermediate page and the tail all get
		// time during travel, with the lead and tail holds on either end.
		page := min(steps, int(progress*float64(steps+1)))
		if playing && page < steps {
			wake := start + time.Duration(float64(end-start)*float64(page+1)/float64(steps+1))
			wait = max(time.Millisecond, wake-pos)
		}
		return overflow * float32(page) / float32(steps), wait, false
	}
	return float32(progress) * overflow, 0, playing
}

func paintNotchLyric(p *ui.Painter, r ui.Rect, text *ui.TextLayout, center, offset, alpha float32) {
	if alpha <= 0 {
		return
	}
	y := center - text.Height/2
	overflow := text.Width - r.W
	if overflow <= 0 {
		p.Text(text, r.X+(r.W-text.Width)/2, y, white.Alpha(alpha))
		return
	}
	line := ui.Rect{X: r.X, Y: y, W: r.W, H: text.Height}
	p.Clip(line, 0, func() {
		p.Text(text, r.X-offset, y, white.Alpha(alpha))
		const edge = 12
		if w := min(edge, r.W/2, offset); w > 0 {
			p.FillGradient(ui.Rect{X: r.X, Y: y, W: w, H: line.H}, notchLyricFadeIn, 0)
		}
		if w := min(edge, r.W/2, overflow-offset); w > 0 {
			p.FillGradient(ui.Rect{X: r.X + r.W - w, Y: y, W: w, H: line.H}, notchLyricFadeOut, 0)
		}
	})
}
