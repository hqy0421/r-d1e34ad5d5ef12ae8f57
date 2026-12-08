package archive

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"languagerelay/internal/model"
)

var ErrExists = errors.New("show already exists")
var ErrMissing = errors.New("show does not exist")

// Store owns a directory for one process. HTTP routes pass validated keys.
type Store struct {
	dir string
	mu  sync.RWMutex
}

type Snapshot struct {
	Show   model.Show
	SHA256 string
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) Create(show model.Show) (Snapshot, error) {
	raw, err := json.Marshal(show)
	if err != nil {
		return Snapshot{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.dir, show.ID+".json")
	if _, err := os.Stat(path); err == nil {
		return Snapshot{}, ErrExists
	} else if !errors.Is(err, os.ErrNotExist) {
		return Snapshot{}, err
	}
	tmp, err := os.CreateTemp(s.dir, ".incoming-*")
	if err != nil {
		return Snapshot{}, err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(raw)
	if writeErr == nil {
		writeErr = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return Snapshot{}, err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return Snapshot{}, err
	}
	return snapshot(show, raw), nil
}

func (s *Store) Load(id string) (Snapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	raw, err := os.ReadFile(filepath.Join(s.dir, id+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return Snapshot{}, ErrMissing
	}
	if err != nil {
		return Snapshot{}, err
	}
	var show model.Show
	if err := json.Unmarshal(raw, &show); err != nil {
		return Snapshot{}, err
	}
	if show.ID != id {
		return Snapshot{}, fmt.Errorf("archive key and document disagree")
	}
	return snapshot(show, raw), nil
}

func (s *Store) List() ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".json") {
			ids = append(ids, strings.TrimSuffix(entry.Name(), ".json"))
		}
	}
	sort.Strings(ids)
	return ids, nil
}

func snapshot(show model.Show, raw []byte) Snapshot {
	sum := sha256.Sum256(raw)
	return Snapshot{Show: show, SHA256: hex.EncodeToString(sum[:])}
}
