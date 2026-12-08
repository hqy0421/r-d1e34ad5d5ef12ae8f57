package confirm

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"languagerelay/internal/archive"
	"languagerelay/internal/ingest"
)

type Store struct {
	dir string
	mu  sync.RWMutex
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("open confirmation archive: %w", err)
	}
	return &Store{dir: dir}, nil
}

func (s *Store) filename(show string) (string, error) {
	if !ingest.ValidKey(show) {
		return "", Invalid{"invalid show id"}
	}
	return filepath.Join(s.dir, show+".json"), nil
}

func (s *Store) read(show string) (Record, error) {
	path, err := s.filename(show)
	if err != nil {
		return Record{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Record{Items: []Confirmation{}}, nil
	}
	if err != nil {
		return Record{}, err
	}
	var record Record
	if err := json.Unmarshal(data, &record); err != nil || record.Items == nil || record.Version < 1 {
		return Record{}, errors.New("invalid saved confirmation record")
	}
	return record, nil
}

func (s *Store) Load(show string) (Record, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.read(show)
}

// Confirm validates the entry against the archived show and stores it.
// A failed confirmation writes nothing and leaves the record untouched.
func (s *Store) Confirm(snapshot archive.Snapshot, input Entry) (Record, bool, error) {
	if err := check(snapshot, input); err != nil {
		return Record{}, false, err
	}
	replaced := false
	record, err := s.commit(snapshot.Show.ID, input.Version, func(current *Record) error {
		var err error
		replaced, err = current.confirm(input, time.Now())
		return err
	})
	return record, replaced, err
}

func (s *Store) commit(show string, version int64, apply func(*Record) error) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.read(show)
	if err != nil {
		return Record{}, err
	}
	if version != record.Version {
		return Record{}, ErrStale
	}
	if err := apply(&record); err != nil {
		return Record{}, err
	}
	if record.Version != version {
		if err := s.write(show, record); err != nil {
			return Record{}, err
		}
	}
	return record, nil
}

func (s *Store) write(show string, record Record) error {
	path, err := s.filename(show)
	if err != nil {
		return err
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, ".confirmations-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
