package analysis

import (
	"cmp"
	"slices"

	"languagerelay/internal/model"
	"languagerelay/internal/replay"
)

type Counts struct {
	Covered     int `json:"covered"`
	Late        int `json:"late"`
	Broken      int `json:"broken"`
	Missing     int `json:"missing"`
	Unconfirmed int `json:"unconfirmed"`
}

func (c *Counts) add(status string) {
	switch status {
	case replay.Covered:
		c.Covered++
	case replay.Late:
		c.Late++
	case replay.Broken:
		c.Broken++
	case replay.Missing:
		c.Missing++
	case replay.Unconfirmed:
		c.Unconfirmed++
	}
}

type SegmentCard struct {
	Origin      model.Segment `json:"origin"`
	Counts      Counts        `json:"counts"`
	DemandCount int           `json:"demand_count"`
	Observed    bool          `json:"observed"`
}

type TargetCard struct {
	Language string `json:"language"`
	Counts   Counts `json:"counts"`
}

type Overview struct {
	ShowID   string        `json:"show_id"`
	AsOfMS   int64         `json:"as_of_ms"`
	LatestMS int64         `json:"latest_ms"`
	Counts   Counts        `json:"counts"`
	Segments []SegmentCard `json:"segments"`
	Targets  []TargetCard  `json:"targets"`
}

func Describe(show model.Show, scope replay.Scope, confirmed replay.Confirmations) Overview {
	report := replay.Run(show, scope, confirmed)
	view := Overview{
		ShowID:   show.ID,
		AsOfMS:   report.AsOfMS,
		Segments: []SegmentCard{},
		Targets:  []TargetCard{},
	}
	origins := make(map[string]*SegmentCard, len(show.Segments))
	targets := make(map[string]*TargetCard)
	for _, origin := range show.Segments {
		view.LatestMS = max(view.LatestMS, origin.AtMS)
		if scope.SegmentID != "" && scope.SegmentID != origin.ID {
			continue
		}
		origins[origin.ID] = &SegmentCard{Origin: origin, Observed: origin.AtMS <= report.AsOfMS}
	}
	for _, handoff := range show.Handoffs {
		view.LatestMS = max(view.LatestMS, handoff.VoicedMS)
	}
	for _, demand := range show.Demands {
		if item := origins[demand.SegmentID]; item != nil {
			item.DemandCount++
		}
	}
	for _, item := range report.Results {
		view.Counts.add(item.Status)
		origins[item.Origin.ID].Counts.add(item.Status)
		if targets[item.Demand.Target] == nil {
			targets[item.Demand.Target] = &TargetCard{Language: item.Demand.Target}
		}
		targets[item.Demand.Target].Counts.add(item.Status)
	}
	for _, part := range origins {
		view.Segments = append(view.Segments, *part)
	}
	slices.SortFunc(view.Segments, func(a, b SegmentCard) int {
		return cmp.Or(cmp.Compare(a.Origin.AtMS, b.Origin.AtMS), cmp.Compare(a.Origin.ID, b.Origin.ID))
	})
	for _, part := range targets {
		view.Targets = append(view.Targets, *part)
	}
	slices.SortFunc(view.Targets, func(a, b TargetCard) int {
		return cmp.Compare(a.Language, b.Language)
	})
	return view
}
