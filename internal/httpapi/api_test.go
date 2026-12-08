package httpapi_test

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"languagerelay/internal/archive"
	"languagerelay/internal/httpapi"
	"languagerelay/internal/replay"
)

func TestForumThroughHTTP(t *testing.T) {
	input, err := os.ReadFile("../../fixtures/forum.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	api := openAPI(t, dir)
	created := request(api, "POST", "/shows", input)
	checkCode(t, created, 201)
	if created.Header().Get("Location") != "/shows/harbor-forum" {
		t.Fatal(created.Header())
	}
	checkCode(t, request(api, "POST", "/shows", input), 409)

	// Reopening the store must read the same data and evidence fingerprint.
	api = openAPI(t, dir)
	checkCode(t, request(api, "GET", "/shows", nil), 200)
	source := request(api, "GET", "/shows/harbor-forum", nil)
	checkCode(t, source, 200)
	sha := source.Header().Get("X-Snapshot-SHA256")
	if len(sha) != 64 || !strings.Contains(created.Body.String(), sha) {
		t.Fatalf("snapshot fingerprint drifted: %q", sha)
	}
	full := getReport(t, api, "")
	statuses := map[string]string{}
	for _, result := range full.Results {
		statuses[result.Demand.ID] = result.Status
	}
	want := map[string]string{
		"intro-de": "covered", "intro-it": "late", "intro-fr": "covered",
		"question-es": "broken", "closing-de": "broken", "closing-it": "missing",
		"remarks-es": "unconfirmed",
	}
	if !reflect.DeepEqual(statuses, want) {
		t.Fatalf("statuses=%v", statuses)
	}
	german := full.Results[0]
	if german.SelectedID != "intro-relay-de" || len(german.Chain) != 2 ||
		german.Chain[0].WindowID != "w-es-en" || german.Chain[1].ParentID != "intro-pivot" ||
		german.Chain[0].LatencyMS != 400 || german.Chain[1].LatencyMS != 400 ||
		german.ElapsedMS == nil || *german.ElapsedMS != 800 {
		t.Fatalf("unexpected German handoffs: %+v", german)
	}
	if len(german.Candidates) != 2 || german.Candidates[0].Fault == nil ||
		german.Candidates[0].Fault.Code != "heard_before_ready" {
		t.Fatalf("rejected attempt missing: %+v", german.Candidates)
	}
	checkFault(t, full.Results[3], "direction_not_covered")
	checkFault(t, full.Results[4], "upstream_unobserved")

	// The tentatively recorded sources both enter the raw replay, each with
	// its own verdict, and the delivery waits for staff confirmation.
	remarks := full.Results[6]
	if remarks.Demand.ID != "remarks-es" || len(remarks.Candidates) != 1 {
		t.Fatalf("unexpected remarks result: %+v", remarks)
	}
	tentative := remarks.Candidates[0]
	if tentative.ID != "remarks-relay-es" || tentative.Fault != nil || tentative.ElapsedMS != nil ||
		tentative.Confirmed != "" || len(tentative.Sources) != 2 {
		t.Fatalf("tentative candidate mishandled: %+v", tentative)
	}
	if tentative.Sources[0].ParentID != "remarks-pivot-fr" || tentative.Sources[0].Fault != nil ||
		tentative.Sources[0].ElapsedMS == nil || *tentative.Sources[0].ElapsedMS != 900 {
		t.Fatalf("workable source missing: %+v", tentative.Sources[0])
	}
	if tentative.Sources[1].ParentID != "remarks-late-fr" || tentative.Sources[1].Fault == nil ||
		tentative.Sources[1].Fault.Code != "heard_before_ready" ||
		tentative.Sources[1].Fault.RelatedID != "remarks-late-fr" {
		t.Fatalf("broken source should say why: %+v", tentative.Sources[1])
	}

	prior := getReport(t, api, "?segment=intro&at_ms=1799")
	if len(prior.Results) != 3 || prior.Results[0].Status != "broken" || prior.Results[1].Status != "covered" ||
		prior.Results[2].Status != "missing" {
		t.Fatalf("wrong historical replay: %+v", prior)
	}
	exact := getReport(t, api, "?segment=intro&at_ms=1800")
	if exact.Results[0].Status != "covered" {
		t.Fatalf("output at cutoff should be visible: %+v", exact)
	}

	response := request(api, "GET", "/shows/harbor-forum/evidence?segment=intro&at_ms=1800", nil)
	checkCode(t, response, 200)
	if response.Header().Get("X-Snapshot-SHA256") != sha {
		t.Fatal("evidence came from a different snapshot")
	}
	rows, err := csv.NewReader(response.Body).ReadAll()
	if err != nil || len(rows) != 4 {
		t.Fatalf("invalid CSV: rows=%d err=%v", len(rows), err)
	}
	columns := make(map[string]int)
	for i, name := range rows[0] {
		columns[name] = i
	}
	for field, expected := range map[string]string{
		"snapshot_sha256": sha, "as_of_ms": "1800", "segment_id": "intro", "hop1_id": "intro-pivot",
		"hop2_parent_id": "intro-pivot", "hop2_to": "de", "hop2_wait_ms": "100", "elapsed_ms": "800",
	} {
		i, ok := columns[field]
		if !ok || rows[1][i] != expected {
			t.Errorf("field %s: expected %q, row %v", field, expected, rows[1])
		}
	}
}

func TestImportAndScopeBoundaries(t *testing.T) {
	api := openAPI(t, t.TempDir())
	input := []byte(`{
		"id":"boundary",
		"segments":[{"id":"a","speaker":"reader","language":"es","at_ms":0}],
		"demands":[{"id":"d","segment_id":"a","target":"en","budget_ms":10}],
		"windows":[{"id":"w","booth":"desk","from":"es","to":"en","start_ms":0,"end_ms":20}],
		"handoffs":[
			{"id":"end","segment_id":"a","booth":"desk","from":"es","to":"en","heard_ms":0,"voiced_ms":20},
			{"id":"ref","segment_id":"a","parent_id":"ref","booth":"desk","from":"es","to":"en","heard_ms":0,"voiced_ms":5},
			{"id":"z","segment_id":"a","booth":"desk","from":"es","to":"en","heard_ms":0,"voiced_ms":10},
			{"id":"b","segment_id":"a","booth":"desk","from":"es","to":"en","heard_ms":0,"voiced_ms":10}
		]
	}`)
	checkCode(t, request(api, "POST", "/shows", append(append([]byte{}, input...), []byte("{}")...)), 400)
	checkCode(t, request(api, "POST", "/shows", bytes.Replace(input, []byte("boundary"), []byte("../x"), 1)), 400)
	checkCode(t, request(api, "GET", "/shows/boundary", nil), 404)
	checkCode(t, request(api, "POST", "/shows", input), 201)
	response := request(api, "GET", "/shows/boundary/replay", nil)
	checkCode(t, response, 200)
	var report replay.Report
	if err := json.NewDecoder(response.Body).Decode(&report); err != nil {
		t.Fatal(err)
	}
	result := report.Results[0]
	if result.SelectedID != "b" || result.Status != replay.Covered || len(result.Candidates) != 4 ||
		result.Candidates[0].Fault == nil || result.Candidates[0].Fault.Code != "cyclic_reference" ||
		result.Candidates[3].Fault == nil || result.Candidates[3].Fault.Code != "outside_coverage" {
		t.Fatalf("wrong boundary semantics: %+v", result)
	}
	for _, route := range []string{"/replay", "/evidence"} {
		base := "/shows/boundary" + route
		checkCode(t, request(api, "GET", base+"?segment=missing", nil), 404)
		checkCode(t, request(api, "GET", base+"?at_ms=0&at_ms=1", nil), 400)
		checkCode(t, request(api, "GET", base+"?at_ms=0;at_ms=1", nil), 400)
		checkCode(t, request(api, "GET", base+"?at_ms=0", nil), 200)
	}
}

func checkFault(t *testing.T, result replay.Result, code string) {
	t.Helper()
	if len(result.Candidates) != 1 || result.Candidates[0].Fault == nil || result.Candidates[0].Fault.Code != code {
		t.Fatalf("wrong break for %s: %+v", result.Demand.ID, result.Candidates)
	}
}

func TestTentativeSourceValidation(t *testing.T) {
	api := openAPI(t, t.TempDir())
	show := func(id, relay string) []byte {
		return []byte(`{
			"id":"` + id + `",
			"segments":[{"id":"a","speaker":"reader","language":"en","at_ms":0}],
			"demands":[{"id":"d","segment_id":"a","target":"es","budget_ms":100}],
			"windows":[
				{"id":"w1","booth":"x","from":"en","to":"fr","start_ms":0,"end_ms":100},
				{"id":"w2","booth":"y","from":"fr","to":"es","start_ms":0,"end_ms":100}
			],
			"handoffs":[
				{"id":"p1","segment_id":"a","booth":"x","from":"en","to":"fr","heard_ms":10,"voiced_ms":20},
				{"id":"p2","segment_id":"a","booth":"x","from":"en","to":"fr","heard_ms":10,"voiced_ms":30},
				` + relay + `
			]
		}`)
	}
	relay := func(parents string) string {
		return `{"id":"r","segment_id":"a",` + parents + `,"booth":"y","from":"fr","to":"es","heard_ms":40,"voiced_ms":50}`
	}
	for _, parents := range []string{
		`"parent_id":"p1","parent_ids":["p2","p3"]`, // committed and tentative together
		`"parent_ids":["p1"]`,                       // a single source is a plain parent_id
		`"parent_ids":["p1","p1"]`,                  // duplicated candidate
		`"parent_ids":["p1","p2","p3","p4","p5"]`,   // too many recorded sources
		`"parent_ids":["p1","?"]`,                   // malformed candidate key
	} {
		checkCode(t, request(api, "POST", "/shows", show("tentative", relay(parents))), 400)
	}
	checkCode(t, request(api, "POST", "/shows", show("tentative", relay(`"parent_ids":["p1","p2"]`))), 201)

	// A recorded candidate may name a handoff that never voiced: the archive
	// keeps the record and the replay faults exactly that source.
	checkCode(t, request(api, "POST", "/shows", show("tentative-gap", relay(`"parent_ids":["p1","ghost"]`))), 201)
	response := request(api, "GET", "/shows/tentative-gap/replay", nil)
	checkCode(t, response, 200)
	var report replay.Report
	if err := json.NewDecoder(response.Body).Decode(&report); err != nil {
		t.Fatal(err)
	}
	result := report.Results[0]
	if result.Status != replay.Unconfirmed || len(result.Candidates) != 1 ||
		len(result.Candidates[0].Sources) != 2 {
		t.Fatalf("expected unconfirmed demand with two sources: %+v", result)
	}
	gap := result.Candidates[0].Sources[1]
	if gap.ParentID != "ghost" || gap.Fault == nil || gap.Fault.Code != "upstream_unobserved" {
		t.Fatalf("missing upstream should fault its source: %+v", gap)
	}
}

func openAPI(t *testing.T, dir string) http.Handler {
	t.Helper()
	store, err := archive.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return httpapi.New(store)
}

func request(api http.Handler, method, uri string, body []byte) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	api.ServeHTTP(response, httptest.NewRequest(method, uri, bytes.NewReader(body)))
	return response
}

func checkCode(t *testing.T, response *httptest.ResponseRecorder, expected int) {
	t.Helper()
	if response.Code != expected {
		t.Fatalf("HTTP %d, want %d: %s", response.Code, expected, response.Body)
	}
}

func getReport(t *testing.T, api http.Handler, query string) replay.Report {
	t.Helper()
	response := request(api, "GET", "/shows/harbor-forum/replay"+query, nil)
	checkCode(t, response, 200)
	var report replay.Report
	if err := json.NewDecoder(response.Body).Decode(&report); err != nil {
		t.Fatal(err)
	}
	return report
}
