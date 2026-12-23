package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"mygo-music/internal/lyrics/source"
)

// lyricFileStore is main-thread owned and reads its JSON map once at construction.
// A corrupt file is reported rather than overwritten with an empty collection.
type lyricFileStore[V any] struct {
	path    string
	data    map[string]V
	loadErr error
}

func newLyricFileStore[V any](path string) lyricFileStore[V] {
	s := lyricFileStore[V]{path: path, data: make(map[string]V)}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s
	}
	if err == nil {
		err = json.Unmarshal(b, &s.data)
	}
	s.loadErr = err
	if s.data == nil {
		s.data = make(map[string]V)
	}
	return s
}

func (s *lyricFileStore[V]) Get(key string) (V, bool) {
	res, ok := s.data[key]
	return res, ok && s.loadErr == nil
}

func (s *lyricFileStore[V]) save() error {
	if s.loadErr != nil {
		return s.loadErr
	}
	b, err := json.Marshal(s.data)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp := s.path + ".part"
	if err = os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err = os.Rename(tmp, s.path); err != nil {
		os.Remove(tmp)
	}
	return err
}

func (s *lyricFileStore[V]) Set(key string, res V) error {
	previous, existed := s.data[key]
	s.data[key] = res
	if err := s.save(); err != nil {
		if existed {
			s.data[key] = previous
		} else {
			delete(s.data, key)
		}
		return err
	}
	return nil
}

func (s *lyricFileStore[V]) Delete(key string) error {
	previous, existed := s.data[key]
	delete(s.data, key)
	if err := s.save(); err != nil {
		if existed {
			s.data[key] = previous
		}
		return err
	}
	return nil
}

// lyricChoicesStore keeps explicit choices separate from settings and caches.
type lyricChoicesStore struct {
	lyricFileStore[source.Result]
}

func newLyricChoicesStore(path string) *lyricChoicesStore {
	return &lyricChoicesStore{newLyricFileStore[source.Result](path)}
}
