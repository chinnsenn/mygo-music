package app

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/lyrics/source"
	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

// Manual queries and previews are independent jobs. Both belong to the track
// captured at open, and neither may outlive the switch or catalogue configuration.
type lyricSearchController struct {
	post                      func(func())
	pl                        *player.Player
	allowed                   func() bool
	providers                 []source.Searcher
	timeout                   time.Duration
	config                    source.Config
	open                      bool
	openSignal                *ui.Signal[bool]
	rev                       *ui.Signal[int]
	target                    *music.Track
	song, singer              string
	songInput, singerInput    *ui.Signal[string]
	searching                 bool
	searchGen                 int
	searchErr                 string
	candidates                []source.Candidate
	srcErrors                 map[string]string
	searchCancel              context.CancelFunc
	selectedCandidate         *source.Candidate
	previewGen                int
	previewLoading            bool
	previewResult             *source.Result
	previewLines              []lyrics.Line
	previewErr                string
	previewCancel             context.CancelFunc
	scrollState, previewState *ui.ScrollState
}

func (a *app) canSearchLyrics(tr *music.Track) bool {
	cur := a.pl.Current()
	return a.settings.LyricFallback && tr != nil && tr.ShowID == "" && cur != nil && tr.Source == cur.Source && tr.ID == cur.ID
}

func (a *app) openLyricSearch(tr *music.Track) {
	if !a.canSearchLyrics(tr) {
		return
	}
	if a.lyricSearch != nil {
		a.lyricSearch.close()
	}
	cfg := a.settings.LyricConfig.Normalized()
	chain := source.NewConfiguredChain(cfg)
	providers := make([]source.Searcher, len(chain.Providers))
	for i, p := range chain.Providers {
		providers[i] = p.(source.Searcher)
	}
	target := *tr
	s := &lyricSearchController{
		post: a.post, pl: a.pl, providers: providers, config: cfg,
		timeout: time.Duration(cfg.TimeoutSeconds) * time.Second,
		open:    true, target: &target, song: tr.Name,
		srcErrors:  make(map[string]string),
		openSignal: a.lyricSearchOpen, rev: a.lyricSearchRev, songInput: ui.NewSignal(tr.Name),
		singerInput: ui.NewSignal(""), scrollState: ui.NewScrollState(), previewState: ui.NewScrollState(),
	}
	if len(tr.Artists) > 0 {
		s.singer = tr.Artists[0].Name
		s.singerInput.Set(s.singer)
	}
	s.allowed = func() bool { return a.canSearchLyrics(s.target) && a.settings.LyricConfig.Normalized() == s.config }
	a.lyricSearch = s
	a.lyricSearchOpen.Set(true)
	bump(a.lyricSearchRev)
}

func (a *app) syncLyricSearch() {
	if s := a.lyricSearch; s != nil && s.open && !s.allowed() {
		s.close()
	}
}

func (s *lyricSearchController) changed() {
	bump(s.rev)
}

func (s *lyricSearchController) valid() bool {
	if !s.open || !s.allowed() {
		s.close()
		return false
	}
	return true
}

func (s *lyricSearchController) cancelJobs() {
	if s.searchCancel != nil {
		s.searchCancel()
		s.searchCancel = nil
	}
	if s.previewCancel != nil {
		s.previewCancel()
		s.previewCancel = nil
	}
	s.searchGen++
	s.previewGen++
}

func (s *lyricSearchController) close() {
	s.cancelJobs()
	s.open = false
	if s.openSignal != nil {
		s.openSignal.Set(false)
	}
	if s.rev != nil {
		bump(s.rev)
	}
	if s.openSignal != nil {
		s.openSignal.Set(false)
	}
	s.target = nil
	s.candidates = nil
	s.selectedCandidate = nil
	s.previewResult = nil
	s.previewLines = nil
	s.searching, s.previewLoading = false, false
	s.changed()
}

func (s *lyricSearchController) submitSearch() {
	if !s.valid() {
		return
	}
	if s.songInput != nil {
		s.song = s.songInput.Get()
		s.singer = s.singerInput.Get()
	}
	song, singer := strings.TrimSpace(s.song), strings.TrimSpace(s.singer)
	if song == "" && singer == "" {
		s.searchErr = T("Enter a song title or artist.")
		s.changed()
		return
	}
	s.cancelJobs()
	gen := s.searchGen
	s.searching = true
	s.searchErr, s.previewErr = "", ""
	s.candidates, s.selectedCandidate = nil, nil
	s.previewResult, s.previewLines = nil, nil
	s.previewLoading = false
	s.srcErrors = make(map[string]string)
	if len(s.providers) == 0 {
		s.searching = false
		s.searchErr = T("Choose a lyric source in Settings first.")
		s.changed()
		return
	}
	s.changed()
	q := source.Query{Title: song, Artist: singer, Album: s.target.Album.Name, Duration: s.target.Length()}
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	s.searchCancel = cancel
	providers, post, timeout := s.providers, s.post, s.timeout
	go func() {
		defer cancel()
		res := source.SearchAll(ctx, providers, q, timeout)
		post(func() {
			if gen != s.searchGen || !s.valid() {
				return
			}
			s.searchCancel = nil
			s.searching = false
			s.candidates = res.Candidates
			for name, err := range res.Errors {
				s.srcErrors[name] = err.Error()
			}
			if len(res.Candidates) == 0 {
				if len(res.Errors) == len(providers) {
					s.searchErr = T("All lyric sources failed. Try again.")
				} else {
					s.searchErr = T("No matching lyrics found.")
				}
			}
			s.changed()
		})
	}()
}

func (s *lyricSearchController) selectCandidate(cand source.Candidate) {
	if !s.valid() {
		return
	}
	if s.previewCancel != nil {
		s.previewCancel()
		s.previewCancel = nil
	}
	s.previewGen++
	gen := s.previewGen
	s.selectedCandidate = &cand
	s.previewLoading = true
	s.previewResult, s.previewLines = nil, nil
	s.previewErr = ""
	s.changed()
	var provider source.Searcher
	for _, p := range s.providers {
		if p.Name() == cand.Provider {
			provider = p
			break
		}
	}
	if provider == nil {
		s.previewLoading = false
		s.previewErr = T("Lyric source is no longer available.")
		s.changed()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	s.previewCancel = cancel
	post := s.post
	go func() {
		defer cancel()
		res, err := provider.Fetch(ctx, cand)
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		lines := lyrics.FromSource(&music.Lyrics{LRC: res.LRC, Translation: res.Translation})
		post(func() {
			if gen != s.previewGen || !s.valid() {
				return
			}
			s.previewCancel = nil
			s.previewLoading = false
			if err != nil {
				s.previewErr = Tf("Couldn't load lyrics: %s", err)
				s.changed()
				return
			}
			if len(lines) == 0 {
				s.previewErr = T("This result has no usable timed lyrics.")
				s.changed()
				return
			}
			res.Source = cand.Provider
			s.previewResult, s.previewLines = &res, lines
			s.changed()
		})
	}()
}

func (s *lyricSearchController) applyChosen() error {
	if !s.valid() {
		return player.ErrStaleTrack
	}
	if s.previewResult == nil {
		return player.ErrUnusableLyrics
	}
	if err := s.pl.ApplyManualLyrics(s.target, *s.previewResult); err != nil {
		return err
	}
	s.close()
	return nil
}

func (s *lyricSearchController) resetToAuto() error {
	if !s.valid() {
		return player.ErrStaleTrack
	}
	if err := s.pl.ResetManualLyrics(s.target); err != nil {
		return err
	}
	s.close()
	return nil
}
