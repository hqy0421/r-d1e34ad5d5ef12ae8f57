package ingest

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"

	"languagerelay/internal/model"
)

const maxRows = 2000
const maxDemandsPerTarget = 16
const maxSourceCandidates = 4

var (
	key      = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_-]{0,47}$")
	language = regexp.MustCompile("^[a-z]{2,3}(-[a-z0-9]{2,8}){0,2}$")
)

func ValidKey(value string) bool {
	return key.MatchString(value)
}

func Decode(body io.Reader) (model.Show, error) {
	wire := json.NewDecoder(body)
	wire.DisallowUnknownFields()
	var show model.Show
	if err := wire.Decode(&show); err != nil {
		return show, fmt.Errorf("decode show: %w", err)
	}
	if err := wire.Decode(new(any)); err != io.EOF {
		if err == nil {
			return show, fmt.Errorf("expected one JSON document")
		}
		return show, fmt.Errorf("after show document: %w", err)
	}
	return show, validate(show)
}

func validate(show model.Show) error {
	if !ValidKey(show.ID) {
		return fmt.Errorf("invalid show id")
	}
	if len(show.Segments) == 0 || len(show.Demands) == 0 {
		return fmt.Errorf("a show needs original segments and demands")
	}
	segments := make(map[string]model.Segment, len(show.Segments))
	for _, count := range []int{len(show.Segments), len(show.Demands), len(show.Windows), len(show.Handoffs)} {
		if count > maxRows {
			return fmt.Errorf("at most %d rows per collection", maxRows)
		}
	}
	for _, segment := range show.Segments {
		if !ValidKey(segment.ID) || !ValidKey(segment.Speaker) || !language.MatchString(segment.Language) || !instant(segment.AtMS) {
			return fmt.Errorf("invalid segment %q", segment.ID)
		}
		if _, ok := segments[segment.ID]; ok {
			return fmt.Errorf("duplicate segment %q", segment.ID)
		}
		segments[segment.ID] = segment
	}
	ids := make(map[string]bool)
	demandCounts := make(map[[2]string]int)
	for _, demand := range show.Demands {
		segment, ok := segments[demand.SegmentID]
		if !ValidKey(demand.ID) || !ok || !language.MatchString(demand.Target) ||
			demand.Target == segment.Language || !instant(demand.BudgetMS) {
			return fmt.Errorf("invalid demand %q", demand.ID)
		}
		if ids[demand.ID] {
			return fmt.Errorf("duplicate demand %q", demand.ID)
		}
		ids[demand.ID] = true
		scope := [2]string{demand.SegmentID, demand.Target}
		demandCounts[scope]++
		if demandCounts[scope] > maxDemandsPerTarget {
			return fmt.Errorf("at most %d demands per segment and target", maxDemandsPerTarget)
		}
	}
	clear(ids)
	for _, window := range show.Windows {
		if !ValidKey(window.ID) || !ValidKey(window.Booth) || !direction(window.From, window.To) ||
			!instant(window.StartMS) || !instant(window.EndMS) || window.StartMS >= window.EndMS {
			return fmt.Errorf("invalid window %q", window.ID)
		}
		if ids[window.ID] {
			return fmt.Errorf("duplicate window %q", window.ID)
		}
		ids[window.ID] = true
	}
	clear(ids)
	for _, handoff := range show.Handoffs {
		_, ok := segments[handoff.SegmentID]
		if !ValidKey(handoff.ID) || !ValidKey(handoff.Booth) || !ok ||
			(handoff.ParentID != "" && !ValidKey(handoff.ParentID)) || !direction(handoff.From, handoff.To) ||
			!instant(handoff.HeardMS) || !instant(handoff.VoicedMS) || !sources(handoff) {
			return fmt.Errorf("invalid handoff %q", handoff.ID)
		}
		if ids[handoff.ID] {
			return fmt.Errorf("duplicate handoff %q", handoff.ID)
		}
		ids[handoff.ID] = true
	}
	return nil
}

// sources checks the tentatively recorded upstream candidates: they replace
// parent_id, come in pairs or more, and name each candidate at most once.
func sources(handoff model.Handoff) bool {
	if len(handoff.ParentIDs) == 0 {
		return true
	}
	if handoff.ParentID != "" || len(handoff.ParentIDs) < 2 || len(handoff.ParentIDs) > maxSourceCandidates {
		return false
	}
	seen := make(map[string]bool, len(handoff.ParentIDs))
	for _, parent := range handoff.ParentIDs {
		if !ValidKey(parent) || seen[parent] {
			return false
		}
		seen[parent] = true
	}
	return true
}

func direction(from, to string) bool {
	return from != to && language.MatchString(from) && language.MatchString(to)
}

func instant(ms int64) bool {
	return ms >= 0 && ms <= model.MaxMS
}
