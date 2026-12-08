package httpapi

import (
	"log/slog"
	"net/http"
	"net/url"

	"languagerelay/internal/analysis"
	"languagerelay/internal/evidence"
	"languagerelay/internal/replay"
)

func (d workbench) reviewCSV(w http.ResponseWriter, req *http.Request) {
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
	confirmations, err := d.confirms.Load(snap.Show.ID)
	if err != nil {
		confirmError(w, err)
		return
	}
	report := analysis.Select(replay.Run(snap.Show, scope, confirmations.Parents()), filter)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename="+snap.Show.ID+"-review.csv")
	if err := evidence.WriteReviewCSV(w, report, snap.SHA256); err != nil {
		slog.Warn("stream review list", "show", snap.Show.ID, "error", err)
	}
}
