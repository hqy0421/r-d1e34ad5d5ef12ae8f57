package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"languagerelay/internal/analysis"
	"languagerelay/internal/notebook"
	"languagerelay/internal/replay"
	"languagerelay/internal/webui"
)

func parseBriefing(query url.Values) (analysis.ItemFilter, error) {
	filters := analysis.ItemFilter{}
	for key, output := range map[string]*string{"target": &filters.Target, "status": &filters.Status, "search": &filters.Search} {
		values, provided := query[key]
		if !provided {
			continue
		}
		if len(values) != 1 || len(values[0]) > 100 || strings.TrimSpace(values[0]) == "" {
			return filters, errors.New("invalid briefing filter")
		}
		*output = values[0]
		query.Del(key)
	}
	switch filters.Status {
	case "", replay.Covered, replay.Broken, replay.Late, replay.Missing, replay.Unconfirmed:
		return filters, nil
	default:
		return filters, errors.New("unrecognized delivery status")
	}
}

func visibleNotes(items []notebook.Note, replay replay.Report) []notebook.Note {
	demands := make(map[string]bool, len(replay.Results))
	for _, item := range replay.Results {
		demands[item.Demand.ID] = true
	}
	var selected []notebook.Note
	for _, note := range items {
		if demands[note.Evidence.DemandID] && note.Evidence.AtMS <= replay.AsOfMS {
			selected = append(selected, note)
		}
	}
	return selected
}

func (d workbench) briefing(w http.ResponseWriter, req *http.Request) {
	viewHeaders(w)
	snap, ok := d.load(w, req)
	if !ok {
		return
	}
	query, err := url.ParseQuery(req.URL.RawQuery)
	if err != nil {
		problem(w, http.StatusBadRequest, "invalid query encoding")
		return
	}
	filter, err := parseBriefing(query)
	if err != nil {
		problem(w, http.StatusBadRequest, err.Error())
		return
	}
	scope, ok := parseScope(w, copyQuery(req, query), snap.Show)
	if !ok {
		return
	}
	data, err := d.notes.Load(snap.Show.ID)
	if err != nil {
		noteError(w, err)
		return
	}
	confirmations, err := d.confirms.Load(snap.Show.ID)
	if err != nil {
		confirmError(w, err)
		return
	}
	selected := analysis.Select(replay.Run(snap.Show, scope, confirmations.Parents()), filter)
	view := webui.Briefing{
		Report: selected,
		SHA256: snap.SHA256,
		Notes:  visibleNotes(data.Items, selected),
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'")
	if err := webui.PrintBriefing(w, view); err != nil {
		req.Close = true
	}
}
