// Package confirm keeps staff confirmations of tentatively recorded
// handoff sources. Confirmations live outside the show archive: a failed
// confirmation never touches the original record, and downloads keep
// showing every recorded candidate.
package confirm

import (
	"errors"
	"time"

	"languagerelay/internal/archive"
)

var ErrStale = errors.New("confirmations changed; reload before editing")
var ErrUnknownHandoff = errors.New("handoff does not exist")

type Invalid struct {
	Reason string
}

func (p Invalid) Error() string { return p.Reason }

// Confirmation records which recorded source candidate staff confirmed
// for one handoff.
type Confirmation struct {
	HandoffID string `json:"handoff_id"`
	ParentID  string `json:"parent_id"`
	Created   string `json:"created"`
	Updated   string `json:"updated"`
}

type Record struct {
	Version int64          `json:"version"`
	Items   []Confirmation `json:"items"`
}

type Entry struct {
	Version   int64  `json:"version"`
	HandoffID string `json:"handoff_id"`
	ParentID  string `json:"parent_id"`
}

// Parents flattens the record into the handoff → confirmed source map
// that replay applies.
func (r Record) Parents() map[string]string {
	parents := make(map[string]string, len(r.Items))
	for _, item := range r.Items {
		parents[item.HandoffID] = item.ParentID
	}
	return parents
}

// check accepts only a candidate that the handoff recorded this time.
func check(snap archive.Snapshot, input Entry) error {
	for _, hop := range snap.Show.Handoffs {
		if hop.ID != input.HandoffID {
			continue
		}
		if len(hop.ParentIDs) == 0 {
			return Invalid{"handoff has no recorded source candidates"}
		}
		for _, parent := range hop.ParentIDs {
			if parent == input.ParentID {
				return nil
			}
		}
		return Invalid{"confirmation must name a recorded source candidate"}
	}
	return ErrUnknownHandoff
}

// confirm upserts the confirmation for one handoff. It reports whether an
// existing confirmation was replaced.
func (r *Record) confirm(input Entry, now time.Time) (bool, error) {
	stamp := now.UTC().Format(time.RFC3339Nano)
	for index, row := range r.Items {
		if row.HandoffID != input.HandoffID {
			continue
		}
		if row.ParentID == input.ParentID {
			return true, nil
		}
		r.Items[index].ParentID = input.ParentID
		r.Items[index].Updated = stamp
		r.Version++
		return true, nil
	}
	r.Items = append(r.Items, Confirmation{
		HandoffID: input.HandoffID, ParentID: input.ParentID, Created: stamp, Updated: stamp,
	})
	r.Version++
	return false, nil
}
