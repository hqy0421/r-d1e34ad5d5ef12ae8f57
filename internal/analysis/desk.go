package analysis

import (
	"strings"

	"languagerelay/internal/archive"
	"languagerelay/internal/confirm"
	"languagerelay/internal/replay"
)

type DeskReport struct {
	SnapshotSHA256 string         `json:"snapshot_sha256"`
	Overview       Overview       `json:"overview"`
	Replay         replay.Report  `json:"replay"`
	Confirmations  confirm.Record `json:"confirmations"`
}

func BuildDesk(snap archive.Snapshot, scope replay.Scope, confirmations confirm.Record) DeskReport {
	parents := confirmations.Parents()
	return DeskReport{
		SnapshotSHA256: snap.SHA256,
		Overview:       Describe(snap.Show, replay.Scope{AtMS: scope.AtMS}, parents),
		Replay:         replay.Run(snap.Show, scope, parents),
		Confirmations:  confirmations,
	}
}

type ItemFilter struct {
	Target string
	Status string
	Search string
}

func (f ItemFilter) includes(item replay.Result) bool {
	if (f.Status != "" && item.Status != f.Status) ||
		(f.Target != "" && item.Demand.Target != f.Target) {
		return false
	}
	if f.Search == "" {
		return true
	}
	search := strings.ToLower(f.Search)
	matches := func(text string) bool {
		return strings.Contains(strings.ToLower(text), search)
	}
	if matches(item.Demand.ID) || matches(item.Origin.Speaker) || matches(item.Origin.ID) || matches(item.SelectedID) {
		return true
	}
	for _, candidate := range item.Candidates {
		if matches(candidate.ID) || matches(candidate.Confirmed) ||
			(candidate.Fault != nil && matches(candidate.Fault.Code)) {
			return true
		}
		for _, source := range candidate.Sources {
			if matches(source.ParentID) || (source.Fault != nil && matches(source.Fault.Code)) {
				return true
			}
		}
	}
	return false
}

func Select(report replay.Report, filters ItemFilter) replay.Report {
	selected := make([]replay.Result, 0, len(report.Results))
	for _, row := range report.Results {
		if filters.includes(row) {
			selected = append(selected, row)
		}
	}
	report.Results = selected
	return report
}
