package model

// MaxMS bounds all times on a single show clock to 24 hours.
const MaxMS int64 = 24 * 60 * 60 * 1000

type Show struct {
	ID       string    `json:"id"`
	Segments []Segment `json:"segments"`
	Demands  []Demand  `json:"demands"`
	Windows  []Window  `json:"windows"`
	Handoffs []Handoff `json:"handoffs"`
}

type Segment struct {
	ID       string `json:"id"`
	Speaker  string `json:"speaker"`
	Language string `json:"language"`
	AtMS     int64  `json:"at_ms"`
}

type Demand struct {
	ID        string `json:"id"`
	SegmentID string `json:"segment_id"`
	Target    string `json:"target"`
	BudgetMS  int64  `json:"budget_ms"`
}

// Window permits one language direction on one booth during [StartMS, EndMS).
type Window struct {
	ID      string `json:"id"`
	Booth   string `json:"booth"`
	From    string `json:"from"`
	To      string `json:"to"`
	StartMS int64  `json:"start_ms"`
	EndMS   int64  `json:"end_ms"`
}

// An empty ParentID means the interpreter listened to the original segment.
// ParentIDs tentatively records several upstream candidates instead of
// committing to one; such a handoff counts as delivered only after staff
// confirm one of the recorded candidates.
type Handoff struct {
	ID        string   `json:"id"`
	SegmentID string   `json:"segment_id"`
	ParentID  string   `json:"parent_id,omitempty"`
	ParentIDs []string `json:"parent_ids,omitempty"`
	Booth     string   `json:"booth"`
	From      string   `json:"from"`
	To        string   `json:"to"`
	HeardMS   int64    `json:"heard_ms"`
	VoicedMS  int64    `json:"voiced_ms"`
}
