package replay

import (
	"cmp"
	"slices"

	"languagerelay/internal/model"
)

const (
	Missing = "missing"
	Broken  = "broken"
	Late    = "late"
	Covered = "covered"
)

type Scope struct {
	SegmentID string
	AtMS      *int64
}

type Report struct {
	ShowID    string   `json:"show_id"`
	AsOfMS    int64    `json:"as_of_ms"`
	SegmentID string   `json:"segment_id,omitempty"`
	Results   []Result `json:"results"`
}

type Result struct {
	Origin     model.Segment `json:"origin"`
	Demand     model.Demand  `json:"demand"`
	Status     string        `json:"status"`
	SelectedID string        `json:"selected_id,omitempty"`
	ElapsedMS  *int64        `json:"elapsed_ms,omitempty"`
	Chain      []Step        `json:"chain,omitempty"`
	Candidates []Candidate   `json:"candidates"`
}

type Step struct {
	model.Handoff
	WindowID  string `json:"window_id"`
	ReadyMS   int64  `json:"ready_ms"`
	WaitMS    int64  `json:"wait_ms"`
	WorkMS    int64  `json:"work_ms"`
	LatencyMS int64  `json:"latency_ms"`
}

type Candidate struct {
	ID        string `json:"id"`
	VoicedMS  int64  `json:"voiced_ms"`
	ElapsedMS *int64 `json:"elapsed_ms,omitempty"`
	Fault     *Fault `json:"fault,omitempty"`
}

type Fault struct {
	Code      string `json:"code"`
	AtHop     string `json:"at_hop"`
	RelatedID string `json:"related_id,omitempty"`
}

type deliveryKey struct {
	segment string
	target  string
}

type directionKey struct {
	booth string
	from  string
	to    string
}

type eventIndex struct {
	hops    map[string]model.Handoff
	outputs map[deliveryKey][]model.Handoff
	windows map[directionKey][]model.Window
	dirs    map[string]bool
	asOfMS  int64
}

func Run(show model.Show, scope Scope) Report {
	report := Report{
		ShowID: show.ID, SegmentID: scope.SegmentID, AsOfMS: cutoff(show, scope),
		Results: make([]Result, 0),
	}
	idx := buildIndex(show, report.AsOfMS)
	segments := make(map[string]model.Segment, len(show.Segments))
	for _, segment := range show.Segments {
		segments[segment.ID] = segment
	}
	for _, demand := range show.Demands {
		origin := segments[demand.SegmentID]
		if origin.AtMS > report.AsOfMS || (scope.SegmentID != "" && scope.SegmentID != origin.ID) {
			continue
		}
		report.Results = append(report.Results, idx.resolve(origin, demand))
	}
	slices.SortFunc(report.Results, func(a, b Result) int {
		return cmp.Or(cmp.Compare(a.Origin.AtMS, b.Origin.AtMS),
			cmp.Compare(a.Origin.ID, b.Origin.ID), cmp.Compare(a.Demand.ID, b.Demand.ID))
	})
	return report
}

func cutoff(show model.Show, scope Scope) int64 {
	if scope.AtMS != nil {
		return *scope.AtMS
	}
	var latest int64
	for _, origin := range show.Segments {
		latest = max(latest, origin.AtMS)
	}
	for _, hop := range show.Handoffs {
		latest = max(latest, hop.VoicedMS)
	}
	return latest
}

func buildIndex(show model.Show, asOfMS int64) eventIndex {
	idx := eventIndex{
		hops:    make(map[string]model.Handoff),
		outputs: make(map[deliveryKey][]model.Handoff),
		windows: make(map[directionKey][]model.Window),
		dirs:    make(map[string]bool), asOfMS: asOfMS,
	}
	for _, hop := range show.Handoffs {
		idx.hops[hop.ID] = hop
		if hop.VoicedMS <= asOfMS {
			key := deliveryKey{hop.SegmentID, hop.To}
			idx.outputs[key] = append(idx.outputs[key], hop)
		}
	}
	for _, window := range show.Windows {
		key := directionKey{window.Booth, window.From, window.To}
		idx.windows[key] = append(idx.windows[key], window)
		idx.dirs[window.Booth] = true
	}
	for _, outputs := range idx.outputs {
		slices.SortFunc(outputs, func(a, b model.Handoff) int {
			return cmp.Or(cmp.Compare(a.VoicedMS, b.VoicedMS), cmp.Compare(a.ID, b.ID))
		})
	}
	return idx
}

func (idx eventIndex) resolve(origin model.Segment, demand model.Demand) Result {
	out := Result{Origin: origin, Demand: demand, Status: Missing, Candidates: make([]Candidate, 0)}
	for _, hop := range idx.outputs[deliveryKey{origin.ID, demand.Target}] {
		candidate := Candidate{ID: hop.ID, VoicedMS: hop.VoicedMS}
		chain, problem := idx.trace(origin, hop)
		if problem != nil {
			candidate.Fault = problem
			if out.Status == Missing {
				out.Status = Broken
			}
		} else {
			elapsed := hop.VoicedMS - origin.AtMS
			candidate.ElapsedMS = &elapsed
			if out.SelectedID == "" {
				out.SelectedID, out.Chain, out.ElapsedMS = hop.ID, chain, &elapsed
				out.Status = Covered
				if elapsed > demand.BudgetMS {
					out.Status = Late
				}
			}
		}
		out.Candidates = append(out.Candidates, candidate)
	}
	return out
}

func (idx eventIndex) trace(origin model.Segment, last model.Handoff) ([]Step, *Fault) {
	hops := []model.Handoff{last}
	if last.ParentID != "" {
		parent, exists := idx.hops[last.ParentID]
		switch {
		case !exists || parent.VoicedMS > idx.asOfMS:
			return nil, fault("upstream_unobserved", last.ID, last.ParentID)
		case parent.SegmentID != origin.ID:
			return nil, fault("different_original", last.ID, parent.ID)
		case parent.ID == last.ID || parent.ParentID == last.ID || parent.ParentID == parent.ID:
			return nil, fault("cyclic_reference", last.ID, parent.ID)
		case parent.To != last.From:
			return nil, fault("upstream_language_mismatch", last.ID, parent.ID)
		case parent.ParentID != "":
			return nil, fault("beyond_two_hops", parent.ID, parent.ParentID)
		}
		hops = []model.Handoff{parent, last}
	}
	if hops[0].From != origin.Language {
		return nil, fault("original_language_mismatch", hops[0].ID, origin.ID)
	}
	ready := origin.AtMS
	chain := make([]Step, 0, len(hops))
	for _, hop := range hops {
		if hop.HeardMS < ready {
			return nil, fault("heard_before_ready", hop.ID, hop.ParentID)
		}
		if hop.VoicedMS < hop.HeardMS {
			return nil, fault("voiced_before_heard", hop.ID, "")
		}
		key := directionKey{hop.Booth, hop.From, hop.To}
		windows := idx.windows[key]
		if len(windows) == 0 {
			code := "direction_not_covered"
			if !idx.dirs[hop.Booth] {
				code = "unknown_booth"
			}
			return nil, fault(code, hop.ID, hop.Booth)
		}
		var windowID string
		for _, win := range windows {
			if win.StartMS <= hop.HeardMS && hop.VoicedMS < win.EndMS &&
				(windowID == "" || win.ID < windowID) {
				windowID = win.ID
			}
		}
		if windowID == "" {
			return nil, fault("outside_coverage", hop.ID, hop.Booth)
		}
		chain = append(chain, Step{
			Handoff: hop, WindowID: windowID, ReadyMS: ready,
			WaitMS: hop.HeardMS - ready, WorkMS: hop.VoicedMS - hop.HeardMS, LatencyMS: hop.VoicedMS - ready,
		})
		ready = hop.VoicedMS
	}
	return chain, nil
}

func fault(code, at, related string) *Fault {
	return &Fault{Code: code, AtHop: at, RelatedID: related}
}
