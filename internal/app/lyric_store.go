package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"mygo-music/internal/lyrics/source"
)

// lyricChoicesStore is main-thread owned, separate from settings and lookup caches.
// A corrupt file is reported rather than overwritten with an empty collection.
type lyricChoicesStore struct {
	path    string
	data    map[string]source.Result
	loadErr error
}

func newLyricChoicesStore(path string) *lyricChoicesStore {
	s := &lyricChoicesStore{path: path, data: make(map[string]source.Result)}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s
	}
	if err == nil {
		err = json.Unmarshal(b, &s.data)
	}
	s.loadErr = err
	if s.data == nil {
		s.data = make(map[string]source.Result)
	}
	return s
}

func (s *lyricChoicesStore) Get(key string) (source.Result, bool) {
	res, ok := s.data[key]
	return res, ok && s.loadErr == nil
}

func (s *lyricChoicesStore) save() error {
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

func (s *lyricChoicesStore) Set(key string, res source.Result) error {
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

func (s *lyricChoicesStore) Delete(key string) error {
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
