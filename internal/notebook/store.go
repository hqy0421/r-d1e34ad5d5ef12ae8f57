package notebook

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
	"languagerelay/internal/replay"
)

type Store struct {
	dir string
	mu  sync.RWMutex
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("open follow-up archive: %w", err)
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
		return Record{Items: []Note{}}, nil
	}
	if err != nil {
		return Record{}, err
	}
	var record Record
	if err := json.Unmarshal(data, &record); err != nil || record.Items == nil || record.Version < 1 {
		return Record{}, errors.New("invalid saved follow-up record")
	}
	return record, nil
}

func (s *Store) Load(show string) (Record, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.read(show)
}

func (s *Store) Add(snapshot archive.Snapshot, input Add, confirmed replay.Confirmations) (Record, error) {
	note, err := NewNote(snapshot, input, confirmed, time.Now())
	if err != nil {
		return Record{}, err
	}
	return s.commit(snapshot.Show.ID, input.Version, func(current *Record) error {
		return current.append(note)
	})
}

func (s *Store) Update(show, id string, input Edit) (Record, error) {
	return s.commit(show, input.Version, func(current *Record) error {
		return current.change(id, input, time.Now())
	})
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
	tmp, err := os.CreateTemp(s.dir, ".notes-*")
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
