package analysis

import (
	"cmp"
	"errors"
	"slices"
	"sort"

	"languagerelay/internal/model"
	"languagerelay/internal/replay"
)

type Interval struct {
	StartMS int64 `json:"start_ms"`
	EndMS   int64 `json:"end_ms"`
}

type Track struct {
	Booth    string          `json:"booth"`
	Windows  []model.Window  `json:"windows"`
	Handoffs []model.Handoff `json:"handoffs"`
}

type Timeline struct {
	FocusMS int64           `json:"focus_ms"`
	Bounds  Interval        `json:"bounds"`
	Origins []model.Segment `json:"origins"`
	Tracks  []Track         `json:"tracks"`
	Clipped bool            `json:"clipped"`
}

type Viewport struct {
	BeforeMS int64
	AfterMS  int64
	Booth    string
}

var ErrViewport = errors.New("timeline before and after must be between 0 and 60000 ms, with a nonzero span")

func (v Viewport) bounds(center int64) (Interval, error) {
	if v.BeforeMS < 0 || v.AfterMS < 0 || v.BeforeMS > 60000 || v.AfterMS > 60000 || v.BeforeMS+v.AfterMS == 0 {
		return Interval{}, ErrViewport
	}
	return Interval{max(0, center-v.BeforeMS), min(model.MaxMS, center+v.AfterMS)}, nil
}

func Records(show model.Show, scope replay.Scope, viewport Viewport) (Timeline, error) {
	// Confirmations do not change the observed clock or the recorded lanes.
	report := replay.Run(show, scope, nil)
	bounds, err := viewport.bounds(report.AsOfMS)
	if err != nil {
		return Timeline{}, err
	}
	value := Timeline{FocusMS: report.AsOfMS, Bounds: bounds, Origins: []model.Segment{}, Tracks: []Track{}}
	for _, origin := range show.Segments {
		matches := scope.SegmentID == "" || origin.ID == scope.SegmentID
		if matches && bounds.StartMS <= origin.AtMS && origin.AtMS <= bounds.EndMS && origin.AtMS <= report.AsOfMS {
			value.Origins = append(value.Origins, origin)
		}
	}
	slices.SortFunc(value.Origins, func(a, b model.Segment) int {
		return cmp.Or(cmp.Compare(a.AtMS, b.AtMS), cmp.Compare(a.ID, b.ID))
	})
	tracks := map[string]*Track{}
	track := func(booth string) *Track {
		value := tracks[booth]
		if value == nil {
			value = &Track{Booth: booth, Windows: []model.Window{}, Handoffs: []model.Handoff{}}
			tracks[booth] = value
		}
		return value
	}
	for _, window := range show.Windows {
		if viewport.Booth != "" && window.Booth != viewport.Booth {
			continue
		}
		if window.StartMS <= bounds.EndMS && window.EndMS > bounds.StartMS {
			current := track(window.Booth)
			current.Windows = append(current.Windows, window)
		}
	}
	for _, hop := range show.Handoffs {
		if viewport.Booth != "" && hop.Booth != viewport.Booth {
			continue
		}
		if hop.VoicedMS > report.AsOfMS || (scope.SegmentID != "" && scope.SegmentID != hop.SegmentID) {
			continue
		}
		first, last := min(hop.HeardMS, hop.VoicedMS), max(hop.HeardMS, hop.VoicedMS)
		if first <= bounds.EndMS && last >= bounds.StartMS {
			current := track(hop.Booth)
			current.Handoffs = append(current.Handoffs, hop)
		}
	}
	names := make([]string, 0, len(tracks))
	for name := range tracks {
		names = append(names, name)
	}
	sort.Strings(names)
	value.Clipped = len(names) > 24
	for _, name := range names[:min(24, len(names))] {
		item := tracks[name]
		sortTrack(item)
		value.Tracks = append(value.Tracks, *item)
	}
	return value, nil
}

func sortTrack(track *Track) {
	slices.SortFunc(track.Windows, func(a, b model.Window) int {
		return cmp.Or(cmp.Compare(a.StartMS, b.StartMS), cmp.Compare(a.ID, b.ID))
	})
	slices.SortFunc(track.Handoffs, func(a, b model.Handoff) int {
		return cmp.Or(cmp.Compare(a.VoicedMS, b.VoicedMS), cmp.Compare(a.ID, b.ID))
	})
}
