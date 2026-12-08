package replay

import (
	"cmp"
	"slices"

	"languagerelay/internal/model"
)

const (
	Missing     = "missing"
	Broken      = "broken"
	Late        = "late"
	Covered     = "covered"
	Unconfirmed = "unconfirmed"
)

// Confirmations maps a handoff ID to the recorded source candidate that
// staff confirmed. A nil map means no confirmations are applied.
type Confirmations map[string]string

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
	ID        string   `json:"id"`
	VoicedMS  int64    `json:"voiced_ms"`
	ElapsedMS *int64   `json:"elapsed_ms,omitempty"`
	Fault     *Fault   `json:"fault,omitempty"`
	Sources   []Source `json:"sources,omitempty"`
	Confirmed string   `json:"confirmed,omitempty"`
}

// Source is the verdict for one tentatively recorded upstream candidate.
type Source struct {
	ParentID  string `json:"parent_id"`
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
	hops      map[string]model.Handoff
	outputs   map[deliveryKey][]model.Handoff
	windows   map[directionKey][]model.Window
	dirs      map[string]bool
	confirmed Confirmations
	asOfMS    int64
}

func Run(show model.Show, scope Scope, confirmed Confirmations) Report {
	report := Report{
		ShowID: show.ID, SegmentID: scope.SegmentID, AsOfMS: cutoff(show, scope),
		Results: make([]Result, 0),
	}
	idx := buildIndex(show, report.AsOfMS, confirmed)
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

func buildIndex(show model.Show, asOfMS int64, confirmed Confirmations) eventIndex {
	idx := eventIndex{
		hops:      make(map[string]model.Handoff),
		outputs:   make(map[deliveryKey][]model.Handoff),
		windows:   make(map[directionKey][]model.Window),
		dirs:      make(map[string]bool),
		confirmed: confirmed, asOfMS: asOfMS,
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
	pending, faulted := false, false
	for _, hop := range idx.outputs[deliveryKey{origin.ID, demand.Target}] {
		candidate := Candidate{ID: hop.ID, VoicedMS: hop.VoicedMS}
		var chain []Step
		var problem *Fault
		if len(hop.ParentIDs) != 0 {
			chain, problem = idx.reviewSources(origin, hop, &candidate)
			if candidate.Confirmed == "" {
				switch {
				case workable(candidate.Sources):
					// At least one recorded source verifies, but delivery
					// waits for staff to confirm a recorded candidate.
					pending = true
				default:
					// Every recorded source carries its own fault.
					faulted = true
				}
				out.Candidates = append(out.Candidates, candidate)
				continue
			}
		} else {
			chain, problem = idx.trace(origin, hop, hop.ParentID)
		}
		if problem != nil {
			candidate.Fault = problem
			faulted = true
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
	if out.SelectedID == "" {
		switch {
		case pending:
			out.Status = Unconfirmed
		case faulted:
			out.Status = Broken
		}
	}
	return out
}

func workable(sources []Source) bool {
	for _, source := range sources {
		if source.Fault == nil {
			return true
		}
	}
	return false
}

// reviewSources replays every recorded upstream candidate of a multi-source
// handoff and fills candidate.Sources. When staff confirmed one of the
// recorded candidates it returns that chain's trace for selection.
func (idx eventIndex) reviewSources(origin model.Segment, hop model.Handoff, candidate *Candidate) ([]Step, *Fault) {
	chains := make(map[string][]Step, len(hop.ParentIDs))
	problems := make(map[string]*Fault, len(hop.ParentIDs))
	for _, parent := range hop.ParentIDs {
		chain, problem := idx.trace(origin, hop, parent)
		source := Source{ParentID: parent}
		if problem != nil {
			source.Fault = problem
		} else {
			elapsed := hop.VoicedMS - origin.AtMS
			source.ElapsedMS = &elapsed
		}
		chains[parent], problems[parent] = chain, problem
		candidate.Sources = append(candidate.Sources, source)
	}
	confirmed := idx.confirmed[hop.ID]
	if !slices.Contains(hop.ParentIDs, confirmed) {
		return nil, nil
	}
	candidate.Confirmed = confirmed
	return chains[confirmed], problems[confirmed]
}

func (idx eventIndex) trace(origin model.Segment, last model.Handoff, parentID string) ([]Step, *Fault) {
	hops := []model.Handoff{last}
	if parentID != "" {
		parent, exists := idx.hops[parentID]
		switch {
		case !exists || parent.VoicedMS > idx.asOfMS:
			return nil, fault("upstream_unobserved", last.ID, parentID)
		case parent.SegmentID != origin.ID:
			return nil, fault("different_original", last.ID, parent.ID)
		case parent.ID == last.ID || parent.ParentID == last.ID || parent.ParentID == parent.ID:
			return nil, fault("cyclic_reference", last.ID, parent.ID)
		case parent.To != last.From:
			return nil, fault("upstream_language_mismatch", last.ID, parent.ID)
		case parent.ParentID != "" || len(parent.ParentIDs) != 0:
			return nil, fault("beyond_two_hops", parent.ID, upstreamOf(parent))
		}
		hops = []model.Handoff{parent, last}
	}
	if hops[0].From != origin.Language {
		return nil, fault("original_language_mismatch", hops[0].ID, origin.ID)
	}
	ready := origin.AtMS
	chain := make([]Step, 0, len(hops))
	for i, hop := range hops {
		upstream := ""
		if i != 0 {
			upstream = parentID
		}
		if hop.HeardMS < ready {
			return nil, fault("heard_before_ready", hop.ID, upstream)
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

func upstreamOf(hop model.Handoff) string {
	if hop.ParentID != "" {
		return hop.ParentID
	}
	if len(hop.ParentIDs) != 0 {
		return hop.ParentIDs[0]
	}
	return ""
}

func fault(code, at, related string) *Fault {
	return &Fault{Code: code, AtHop: at, RelatedID: related}
}
