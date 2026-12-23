// [INPUT]: A local file path and per-lyric-version timing adjustments.
// [OUTPUT]: In-memory timing reads and atomic, rollback-safe millisecond saves.
// [POS]: The app's local lyric timing storage, separate from choices and caches.
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md

package app

import (
	"time"

	"mygo-music/internal/player"
)

// lyricOffsetStore is main-thread owned and reads the file only at construction.
// A corrupt file stays untouched, and failed saves restore the in-memory values.
type lyricOffsetStore struct {
	lyricFileStore[int64]
}

var _ player.LyricOffsetStore = (*lyricOffsetStore)(nil)

func newLyricOffsetStore(path string) *lyricOffsetStore {
	s := &lyricOffsetStore{newLyricFileStore[int64](path)}
	if s.loadErr == nil {
		for _, ms := range s.data {
			if ms < -player.MaxLyricOffset.Milliseconds() || ms > player.MaxLyricOffset.Milliseconds() {
				s.loadErr = player.ErrLyricOffsetRange
				break
			}
		}
	}
	return s
}

func (s *lyricOffsetStore) Get(key string) (time.Duration, bool) {
	ms, ok := s.data[key]
	if !ok || ms == 0 || s.loadErr != nil {
		return 0, false
	}
	return time.Duration(ms) * time.Millisecond, true
}

func (s *lyricOffsetStore) Set(key string, offset time.Duration) error {
	if offset < -player.MaxLyricOffset || offset > player.MaxLyricOffset {
		return player.ErrLyricOffsetRange
	}
	ms := offset.Milliseconds()
	if ms == 0 {
		return s.Delete(key)
	}
	if s.loadErr != nil {
		return s.loadErr
	}
	if previous, ok := s.data[key]; ok && previous == ms {
		return nil
	}
	return s.lyricFileStore.Set(key, ms)
}

func (s *lyricOffsetStore) Delete(key string) error {
	if s.loadErr != nil {
		return s.loadErr
	}
	if _, ok := s.data[key]; !ok {
		return nil
	}
	return s.lyricFileStore.Delete(key)
}
