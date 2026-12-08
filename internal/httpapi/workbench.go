package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"

	"languagerelay/internal/analysis"
	"languagerelay/internal/archive"
	"languagerelay/internal/confirm"
	"languagerelay/internal/ingest"
	"languagerelay/internal/notebook"
	"languagerelay/internal/webui"
)

type workbench struct {
	API
	notes    *notebook.Store
	confirms *confirm.Store
}

func WithWorkbench(store *archive.Store, notes *notebook.Store, confirms *confirm.Store) http.Handler {
	base := API{store: store}
	desk := workbench{API: base, notes: notes, confirms: confirms}
	mux := http.NewServeMux()
	mux.Handle("/", New(store))
	mux.Handle("GET /{$}", webui.Assets())
	mux.Handle("GET /desk/", http.StripPrefix("/desk", webui.Assets()))
	mux.HandleFunc("GET /workbench/shows/{id}/view", desk.view)
	mux.HandleFunc("GET /workbench/shows/{id}/timeline", desk.timeline)
	mux.HandleFunc("GET /workbench/shows/{id}/notes", desk.listNotes)
	mux.HandleFunc("POST /workbench/shows/{id}/notes", desk.addNote)
	mux.HandleFunc("PATCH /workbench/shows/{id}/notes/{note}", desk.updateNote)
	mux.HandleFunc("GET /workbench/shows/{id}/confirmations", desk.listConfirmations)
	mux.HandleFunc("POST /workbench/shows/{id}/confirmations", desk.confirmSource)
	mux.HandleFunc("GET /workbench/shows/{id}/briefing", desk.briefing)
	mux.HandleFunc("GET /workbench/shows/{id}/review.csv", desk.reviewCSV)
	mux.HandleFunc("POST /workbench/preview", desk.preview)
	return mux
}

func viewHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func (d workbench) view(w http.ResponseWriter, req *http.Request) {
	viewHeaders(w)
	snap, ok := d.load(w, req)
	if !ok {
		return
	}
	confirmations, err := d.confirms.Load(snap.Show.ID)
	if err != nil {
		confirmError(w, err)
		return
	}
	if scope, ok := parseScope(w, req, snap.Show); ok {
		writeJSON(w, http.StatusOK, analysis.BuildDesk(snap, scope, confirmations))
	}
}

func (d workbench) preview(w http.ResponseWriter, req *http.Request) {
	viewHeaders(w)
	if !jsonType(w, req) {
		return
	}
	body := http.MaxBytesReader(w, req.Body, maxBody)
	defer body.Close()
	show, err := ingest.Decode(body)
	if err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			problem(w, http.StatusRequestEntityTooLarge, "show document exceeds 2 MiB")
		} else {
			problem(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	data := map[string]any{
		"id": show.ID, "segments": len(show.Segments), "windows": len(show.Windows),
		"demands": len(show.Demands), "handoffs": len(show.Handoffs),
	}
	if _, err := d.store.Load(show.ID); err == nil {
		data["existing"] = true
	} else if !errors.Is(err, archive.ErrMissing) {
		archiveError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func parseViewport(input url.Values) (analysis.Viewport, error) {
	viewport := analysis.Viewport{BeforeMS: 2000, AfterMS: 1000}
	for key, value := range map[string]*int64{"before_ms": &viewport.BeforeMS, "after_ms": &viewport.AfterMS} {
		values, ok := input[key]
		if !ok {
			continue
		}
		if len(values) != 1 {
			return viewport, analysis.ErrViewport
		}
		n, err := strconv.ParseInt(values[0], 10, 64)
		if err != nil {
			return viewport, analysis.ErrViewport
		}
		*value = n
		input.Del(key)
	}
	if booths, ok := input["booth"]; ok {
		if len(booths) != 1 || !ingest.ValidKey(booths[0]) {
			return viewport, notebook.Invalid{Reason: "invalid booth"}
		}
		viewport.Booth = booths[0]
		input.Del("booth")
	}
	return viewport, nil
}

func copyQuery(req *http.Request, query url.Values) *http.Request {
	derived := req.Clone(req.Context())
	derived.URL.RawQuery = query.Encode()
	return derived
}

func (d workbench) timeline(w http.ResponseWriter, req *http.Request) {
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
	viewport, err := parseViewport(query)
	if err != nil {
		problem(w, http.StatusBadRequest, err.Error())
		return
	}
	scope, ok := parseScope(w, copyQuery(req, query), snap.Show)
	if !ok {
		return
	}
	lanes, err := analysis.Records(snap.Show, scope, viewport)
	if err != nil {
		problem(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, lanes)
}

func jsonType(w http.ResponseWriter, req *http.Request) bool {
	kind, _, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
	if err != nil || kind != "application/json" {
		problem(w, http.StatusUnsupportedMediaType, "expected application/json")
		return false
	}
	return true
}

func decodeBody(w http.ResponseWriter, req *http.Request, target any) bool {
	if !jsonType(w, req) {
		return false
	}
	defer req.Body.Close()
	body := http.MaxBytesReader(w, req.Body, 8192)
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	err := dec.Decode(target)
	if err == nil {
		if err = dec.Decode(new(any)); errors.Is(err, io.EOF) {
			return true
		}
	}
	var large *http.MaxBytesError
	if errors.As(err, &large) {
		problem(w, http.StatusRequestEntityTooLarge, "document exceeds 8 KiB")
	} else {
		problem(w, http.StatusBadRequest, "invalid JSON document")
	}
	return false
}

func noteError(w http.ResponseWriter, err error) {
	var invalid notebook.Invalid
	switch {
	case errors.Is(err, notebook.ErrStale):
		problem(w, http.StatusConflict, err.Error())
	case errors.Is(err, notebook.ErrNotFound):
		problem(w, http.StatusNotFound, err.Error())
	case errors.Is(err, notebook.ErrCapacity), errors.As(err, &invalid):
		problem(w, http.StatusBadRequest, err.Error())
	default:
		archiveError(w, err)
	}
}

func (d workbench) listNotes(w http.ResponseWriter, req *http.Request) {
	viewHeaders(w)
	if snap, ok := d.load(w, req); ok {
		sheet, err := d.notes.Load(snap.Show.ID)
		if err != nil {
			noteError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sheet)
	}
}

func (d workbench) addNote(w http.ResponseWriter, req *http.Request) {
	viewHeaders(w)
	if snap, ok := d.load(w, req); ok {
		var input notebook.Add
		if !decodeBody(w, req, &input) {
			return
		}
		confirmations, err := d.confirms.Load(snap.Show.ID)
		if err != nil {
			confirmError(w, err)
			return
		}
		record, err := d.notes.Add(snap, input, confirmations.Parents())
		if err != nil {
			noteError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, record)
	}
}

func (d workbench) updateNote(w http.ResponseWriter, req *http.Request) {
	viewHeaders(w)
	if snap, ok := d.load(w, req); ok {
		var input notebook.Edit
		if !decodeBody(w, req, &input) {
			return
		}
		record, err := d.notes.Update(snap.Show.ID, req.PathValue("note"), input)
		if err != nil {
			noteError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, record)
	}
}

func confirmError(w http.ResponseWriter, err error) {
	var invalid confirm.Invalid
	switch {
	case errors.Is(err, confirm.ErrStale):
		problem(w, http.StatusConflict, err.Error())
	case errors.Is(err, confirm.ErrUnknownHandoff):
		problem(w, http.StatusNotFound, err.Error())
	case errors.As(err, &invalid):
		problem(w, http.StatusBadRequest, err.Error())
	default:
		archiveError(w, err)
	}
}

func (d workbench) listConfirmations(w http.ResponseWriter, req *http.Request) {
	viewHeaders(w)
	if snap, ok := d.load(w, req); ok {
		record, err := d.confirms.Load(snap.Show.ID)
		if err != nil {
			confirmError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, record)
	}
}

func (d workbench) confirmSource(w http.ResponseWriter, req *http.Request) {
	viewHeaders(w)
	if snap, ok := d.load(w, req); ok {
		var input confirm.Entry
		if !decodeBody(w, req, &input) {
			return
		}
		record, replaced, err := d.confirms.Confirm(snap, input)
		if err != nil {
			confirmError(w, err)
			return
		}
		if replaced {
			writeJSON(w, http.StatusOK, record)
		} else {
			writeJSON(w, http.StatusCreated, record)
		}
	}
}
