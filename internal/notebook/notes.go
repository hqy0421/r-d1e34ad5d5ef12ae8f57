package notebook

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"languagerelay/internal/archive"
	"languagerelay/internal/replay"
)

var ErrStale = errors.New("notes changed; reload before editing")
var ErrNotFound = errors.New("follow-up note does not exist")
var ErrCapacity = errors.New("a show may have up to 100 follow-up notes")

type Invalid struct {
	Reason string
}

func (p Invalid) Error() string { return p.Reason }

type Link struct {
	DemandID  string `json:"demand_id"`
	SegmentID string `json:"segment_id"`
	AtMS      int64  `json:"at_ms"`
	Status    string `json:"status"`
	SHA256    string `json:"snapshot_sha256"`
}

type Note struct {
	ID       string `json:"id"`
	Text     string `json:"text"`
	Topic    string `json:"topic"`
	State    string `json:"state"`
	Created  string `json:"created"`
	Updated  string `json:"updated"`
	Evidence Link   `json:"evidence"`
}

type Record struct {
	Version int64  `json:"version"`
	Items   []Note `json:"items"`
}

type Add struct {
	Version  int64  `json:"version"`
	DemandID string `json:"demand_id"`
	AtMS     *int64 `json:"at_ms"`
	Topic    string `json:"topic"`
	Text     string `json:"text"`
}

type Edit struct {
	Version int64  `json:"version"`
	State   string `json:"state"`
}

func clean(input string) (string, error) {
	input = strings.TrimSpace(input)
	size := utf8.RuneCountInString(input)
	if size < 1 || size > 400 {
		return "", Invalid{"write between 1 and 400 characters"}
	}
	for _, r := range input {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return "", Invalid{"follow-up text contains a control character"}
		}
	}
	return input, nil
}

func NewNote(snap archive.Snapshot, input Add, confirmed replay.Confirmations, now time.Time) (Note, error) {
	content, err := clean(input.Text)
	if err != nil {
		return Note{}, err
	}
	switch input.Topic {
	case "timing", "source", "operator":
	default:
		return Note{}, Invalid{"choose a follow-up topic"}
	}
	link, err := bind(snap, input, confirmed)
	if err != nil {
		return Note{}, err
	}
	var identity [12]byte
	if _, err := rand.Read(identity[:]); err != nil {
		return Note{}, fmt.Errorf("issue follow-up id: %w", err)
	}
	stamp := now.UTC().Format(time.RFC3339Nano)
	return Note{
		ID: hex.EncodeToString(identity[:]), Text: content, Topic: input.Topic, State: "open",
		Created: stamp, Updated: stamp, Evidence: link,
	}, nil
}

func bind(snap archive.Snapshot, input Add, confirmed replay.Confirmations) (Link, error) {
	if input.AtMS == nil || *input.AtMS < 0 || *input.AtMS > 86400000 {
		return Link{}, Invalid{"choose a time on the show clock"}
	}
	for _, demand := range snap.Show.Demands {
		if demand.ID != input.DemandID {
			continue
		}
		rep := replay.Run(snap.Show, replay.Scope{SegmentID: demand.SegmentID, AtMS: input.AtMS}, confirmed)
		for _, result := range rep.Results {
			if result.Demand.ID == demand.ID {
				return Link{demand.ID, demand.SegmentID, rep.AsOfMS, result.Status, snap.SHA256}, nil
			}
		}
	}
	return Link{}, Invalid{"demand not observed at the selected time"}
}

func (r *Record) append(note Note) error {
	if len(r.Items) >= 100 {
		return ErrCapacity
	}
	r.Items = append(r.Items, note)
	r.Version++
	return nil
}

func (r *Record) change(id string, input Edit, now time.Time) error {
	if input.State != "open" && input.State != "resolved" {
		return Invalid{"state must be open or resolved"}
	}
	for index, row := range r.Items {
		if row.ID != id {
			continue
		}
		if row.State != input.State {
			r.Items[index].State = input.State
			r.Items[index].Updated = now.UTC().Format(time.RFC3339Nano)
			r.Version++
		}
		return nil
	}
	return ErrNotFound
}
