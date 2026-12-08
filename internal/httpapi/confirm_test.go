package httpapi_test

import (
	"encoding/csv"
	"net/http"
	"strings"
	"testing"

	"languagerelay/internal/analysis"
	"languagerelay/internal/confirm"
	"languagerelay/internal/notebook"
)

func deskView(t *testing.T, api http.Handler, query string) analysis.DeskReport {
	t.Helper()
	response := request(api, "GET", work+"/view"+query, nil)
	checkCode(t, response, 200)
	return decode[analysis.DeskReport](t, response)
}

func confirmations(t *testing.T, api http.Handler) confirm.Record {
	t.Helper()
	response := request(api, "GET", work+"/confirmations", nil)
	checkCode(t, response, 200)
	return decode[confirm.Record](t, response)
}

func remarksResult(view analysis.DeskReport) int {
	for i, result := range view.Replay.Results {
		if result.Demand.ID == "remarks-es" {
			return i
		}
	}
	return -1
}

func TestSourceConfirmationFlow(t *testing.T) {
	dir := t.TempDir()
	api := openDesk(t, dir)
	checkCode(t, input(api, "POST", "/shows", forum(t)), 201)
	archived := request(api, "GET", "/shows/harbor-forum", nil)
	sha := archived.Header().Get("X-Snapshot-SHA256")

	// Before any confirmation the desk shows the demand as unconfirmed, even
	// though one recorded source verifies.
	view := deskView(t, api, "?segment=remarks")
	remarks := view.Replay.Results[remarksResult(view)]
	if remarks.Status != "unconfirmed" || view.Confirmations.Version != 0 ||
		len(remarks.Candidates) != 1 || len(remarks.Candidates[0].Sources) != 2 {
		t.Fatalf("expected unconfirmed demand with two sources: %+v", remarks)
	}

	// Failed confirmations are rejected and leave the record untouched.
	stale := []byte(`{"version":3,"handoff_id":"remarks-relay-es","parent_id":"remarks-pivot-fr"}`)
	checkCode(t, input(api, "POST", work+"/confirmations", stale), 409)
	unrecorded := []byte(`{"version":0,"handoff_id":"remarks-relay-es","parent_id":"intro-pivot"}`)
	checkCode(t, input(api, "POST", work+"/confirmations", unrecorded), 400)
	unknown := []byte(`{"version":0,"handoff_id":"no-such-hop","parent_id":"remarks-pivot-fr"}`)
	checkCode(t, input(api, "POST", work+"/confirmations", unknown), 404)
	direct := []byte(`{"version":0,"handoff_id":"intro-pivot","parent_id":"remarks-pivot-fr"}`)
	checkCode(t, input(api, "POST", work+"/confirmations", direct), 400)
	if record := confirmations(t, api); record.Version != 0 || len(record.Items) != 0 {
		t.Fatalf("failed confirmations must not change the record: %+v", record)
	}

	// Confirming a recorded source counts the delivery.
	valid := []byte(`{"version":0,"handoff_id":"remarks-relay-es","parent_id":"remarks-pivot-fr"}`)
	created := input(api, "POST", work+"/confirmations", valid)
	checkCode(t, created, 201)
	if record := decode[confirm.Record](t, created); record.Version != 1 || len(record.Items) != 1 {
		t.Fatalf("confirmation not stored: %+v", record)
	}
	view = deskView(t, api, "?segment=remarks")
	remarks = view.Replay.Results[remarksResult(view)]
	chain := remarks.Candidates[0]
	if remarks.Status != "covered" || remarks.SelectedID != "remarks-relay-es" ||
		remarks.ElapsedMS == nil || *remarks.ElapsedMS != 900 || chain.Confirmed != "remarks-pivot-fr" ||
		len(chain.Sources) != 2 {
		t.Fatalf("confirmed source should deliver: %+v", remarks)
	}

	// A follow-up note bound now captures the confirmed status.
	note := []byte(`{"version":0,"demand_id":"remarks-es","at_ms":12900,"topic":"source","text":"听源已确认"}`)
	createdNote := input(api, "POST", work+"/notes", note)
	checkCode(t, createdNote, 201)
	if sheet := decode[notebook.Record](t, createdNote); sheet.Items[0].Evidence.Status != "covered" {
		t.Fatalf("note should bind the confirmed status: %+v", sheet.Items[0].Evidence)
	}

	// The raw archive replay and the evidence download stay unconfirmed and
	// keep both recorded candidates.
	raw := getReport(t, api, "?segment=remarks")
	if raw.Results[0].Status != "unconfirmed" || raw.Results[0].Candidates[0].Confirmed != "" {
		t.Fatalf("archive replay must not apply confirmations: %+v", raw.Results[0])
	}
	evidence := request(api, "GET", "/shows/harbor-forum/evidence?segment=remarks", nil)
	checkCode(t, evidence, 200)
	rows, err := csv.NewReader(evidence.Body).ReadAll()
	if err != nil || len(rows) != 2 {
		t.Fatalf("invalid evidence CSV: %v", err)
	}
	if !strings.Contains(rows[1][10], "unconfirmed") {
		t.Fatalf("evidence should keep the unconfirmed status: %v", rows[1])
	}
	candidates := rows[1][len(rows[1])-1]
	if !strings.Contains(candidates, "remarks-pivot-fr") || !strings.Contains(candidates, "remarks-late-fr") {
		t.Fatalf("download must keep the recorded candidates: %v", candidates)
	}

	// The workbench review CSV applies the confirmation.
	review := request(api, "GET", work+"/review.csv?segment=remarks", nil)
	checkCode(t, review, 200)
	if !strings.Contains(review.Body.String(), ",covered,") {
		t.Fatalf("workbench list should count the confirmed delivery: %v", review.Body.String())
	}

	// Confirmations never touch the archived show document.
	again := request(api, "GET", "/shows/harbor-forum", nil)
	if again.Header().Get("X-Snapshot-SHA256") != sha {
		t.Fatal("confirmation changed the archived show")
	}

	// Re-confirming the other recorded source replaces the confirmation; its
	// fault stays visible and the demand breaks instead of delivering.
	swap := []byte(`{"version":1,"handoff_id":"remarks-relay-es","parent_id":"remarks-late-fr"}`)
	replaced := input(api, "POST", work+"/confirmations", swap)
	checkCode(t, replaced, 200)
	if record := decode[confirm.Record](t, replaced); record.Version != 2 || len(record.Items) != 1 {
		t.Fatalf("replacement should keep one entry: %+v", record)
	}
	view = deskView(t, api, "?segment=remarks")
	remarks = view.Replay.Results[remarksResult(view)]
	chain = remarks.Candidates[0]
	if remarks.Status != "broken" || chain.Confirmed != "remarks-late-fr" ||
		chain.Fault == nil || chain.Fault.Code != "heard_before_ready" || len(chain.Sources) != 2 {
		t.Fatalf("confirmed broken source should show its fault: %+v", remarks)
	}

	// Confirmations survive a restart.
	api = openDesk(t, dir)
	view = deskView(t, api, "?segment=remarks")
	if record := confirmations(t, api); record.Version != 2 ||
		view.Replay.Results[remarksResult(view)].Status != "broken" {
		t.Fatalf("confirmations should persist: %+v %+v", record, view.Replay.Results)
	}
}
