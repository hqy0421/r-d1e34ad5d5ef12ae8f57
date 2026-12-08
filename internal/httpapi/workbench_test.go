package httpapi_test

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"languagerelay/internal/analysis"
	"languagerelay/internal/archive"
	"languagerelay/internal/confirm"
	"languagerelay/internal/httpapi"
	"languagerelay/internal/notebook"
)

const work = "/workbench/shows/harbor-forum"

func openDesk(t *testing.T, dir string) http.Handler {
	t.Helper()
	data, err := archive.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	book, err := notebook.Open(filepath.Join(dir, "follow-ups"))
	if err != nil {
		t.Fatal(err)
	}
	confirmations, err := confirm.Open(filepath.Join(dir, "confirmations"))
	if err != nil {
		t.Fatal(err)
	}
	return httpapi.WithWorkbench(data, book, confirmations)
}

func forum(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../fixtures/forum.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func input(api http.Handler, method, path string, raw []byte) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	api.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, result *httptest.ResponseRecorder) T {
	t.Helper()
	var target T
	if err := json.NewDecoder(result.Body).Decode(&target); err != nil {
		t.Fatal(err)
	}
	return target
}

func TestDeskInspectionAndBriefingUseActualReplay(t *testing.T) {
	api := openDesk(t, t.TempDir())
	raw := forum(t)
	preview := input(api, "POST", "/workbench/preview", raw)
	checkCode(t, preview, 200)
	if !strings.Contains(preview.Body.String(), `"handoffs":10`) {
		t.Fatal(preview.Body.String())
	}
	checkCode(t, request(api, "GET", "/shows/harbor-forum", nil), 404)
	checkCode(t, input(api, "POST", "/shows", raw), 201)
	checkCode(t, request(api, "GET", "/", nil), 200)
	checkCode(t, request(api, "GET", "/desk/panels/journal.js", nil), 200)
	checkCode(t, request(api, "GET", "/desk/panels/", nil), 404)
	res := request(api, "GET", work+"/view?segment=intro&at_ms=1799", nil)
	checkCode(t, res, 200)
	view := decode[analysis.DeskReport](t, res)
	if view.Replay.AsOfMS != 1799 || len(view.Replay.Results) != 3 || view.Replay.Results[0].Status != "broken" ||
		view.Overview.LatestMS != 12900 || view.Overview.Segments[1].Observed {
		t.Fatalf("unexpected desk: %+v", view)
	}
	brief := request(api, "GET", work+"/briefing?segment=intro&at_ms=1800&target=de", nil)
	checkCode(t, brief, 200)
	if text := brief.Body.String(); !strings.Contains(text, "intro-relay-de") || strings.Contains(text, "intro-fr") ||
		!strings.Contains(text, "intro-early-de") {
		t.Fatal(text)
	}
	table := request(api, "GET", work+"/review.csv?segment=intro&at_ms=1800&status=covered&target=de", nil)
	checkCode(t, table, 200)
	rows, err := csv.NewReader(table.Body).ReadAll()
	if err != nil || len(rows) != 2 || rows[1][6] != "intro-de" || rows[1][1] != view.SnapshotSHA256 {
		t.Fatalf("filtered CSV: %+v %v", rows, err)
	}
}

func TestTimelineDoesNotShowFutureOutputs(t *testing.T) {
	api := openDesk(t, t.TempDir())
	checkCode(t, input(api, "POST", "/shows", forum(t)), 201)
	path := work + "/timeline?before_ms=600&after_ms=100&booth=bruecke&at_ms="
	prior := request(api, "GET", path+"1799", nil)
	checkCode(t, prior, 200)
	window := decode[analysis.Timeline](t, prior)
	if len(window.Tracks) != 1 || len(window.Tracks[0].Windows) != 1 ||
		len(window.Tracks[0].Handoffs) != 1 || window.Tracks[0].Handoffs[0].ID != "intro-early-de" {
		t.Fatalf("prior lanes %+v", window)
	}
	exact := request(api, "GET", path+"1800", nil)
	checkCode(t, exact, 200)
	window = decode[analysis.Timeline](t, exact)
	if len(window.Tracks[0].Handoffs) != 2 || window.Tracks[0].Handoffs[1].ID != "intro-relay-de" {
		t.Fatalf("handoff not visible at exact output: %+v", window)
	}
	checkCode(t, request(api, "GET", work+"/timeline?before_ms=60001", nil), 400)
}

func TestNotesStayBoundToCapturedScopeAndSurviveRestart(t *testing.T) {
	dir := t.TempDir()
	api := openDesk(t, dir)
	checkCode(t, input(api, "POST", "/shows", forum(t)), 201)
	tooSoon := []byte(`{"version":0,"demand_id":"intro-de","at_ms":999,"topic":"timing","text":"come back"}`)
	checkCode(t, input(api, "POST", work+"/notes", tooSoon), 400)
	raw := []byte(`{"version":0,"demand_id":"intro-de","at_ms":1799,"topic":"timing","text":"check <strong>source</strong>"}`)
	checkCode(t, request(api, "POST", work+"/notes", raw), 415)
	created := input(api, "POST", work+"/notes", raw)
	checkCode(t, created, 201)
	record := decode[notebook.Record](t, created)
	item := record.Items[0]
	if record.Version != 1 || item.Evidence.Status != "broken" || item.Evidence.AtMS != 1799 {
		t.Fatal(record)
	}
	api = openDesk(t, dir)
	checkCode(t, input(api, "POST", work+"/notes", raw), 409)
	notePath := work + "/notes/" + item.ID
	checkCode(t, input(api, "PATCH", notePath, []byte(`{"version":0,"state":"resolved"}`)), 409)
	changed := input(api, "PATCH", notePath, []byte(`{"version":1,"state":"resolved"}`))
	checkCode(t, changed, 200)
	updated := decode[notebook.Record](t, changed)
	if updated.Version != 2 || updated.Items[0].State != "resolved" || updated.Items[0].Evidence != item.Evidence {
		t.Fatal(updated)
	}
	earlier := request(api, "GET", work+"/briefing?at_ms=1798", nil)
	if strings.Contains(earlier.Body.String(), "strong&gt;source") {
		t.Fatal("briefing showed a note from a later observation")
	}
	exact := request(api, "GET", work+"/briefing?at_ms=1799&target=de", nil)
	if text := exact.Body.String(); !strings.Contains(text, "&lt;strong&gt;source") || strings.Contains(text, "check <strong>") {
		t.Fatal(text)
	}
}
