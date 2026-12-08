package evidence

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"strconv"

	"languagerelay/internal/archive"
	"languagerelay/internal/replay"
)

var header = []string{
	"show_id", "snapshot_sha256", "as_of_ms", "segment_id", "speaker", "source_language", "origin_ms",
	"demand_id", "target_language", "budget_ms", "status", "elapsed_ms", "selected_id",
	"hop1_id", "hop1_parent_id", "hop1_booth", "hop1_from", "hop1_to", "hop1_window_id",
	"hop1_ready_ms", "hop1_heard_ms", "hop1_voiced_ms", "hop1_wait_ms", "hop1_work_ms", "hop1_latency_ms",
	"hop2_id", "hop2_parent_id", "hop2_booth", "hop2_from", "hop2_to", "hop2_window_id",
	"hop2_ready_ms", "hop2_heard_ms", "hop2_voiced_ms", "hop2_wait_ms", "hop2_work_ms", "hop2_latency_ms",
	"candidates_json",
}

func WriteCSV(output io.Writer, snap archive.Snapshot, scope replay.Scope) error {
	// The evidence download is the raw archive view: recorded source
	// candidates stay visible in candidates_json, unfiltered by confirmations.
	rep := replay.Run(snap.Show, scope, nil)
	writer := csv.NewWriter(output)
	if err := writer.Write(header); err != nil {
		return err
	}
	for _, result := range rep.Results {
		encoded, err := json.Marshal(result.Candidates)
		if err != nil {
			return err
		}
		elapsed := ""
		if result.ElapsedMS != nil {
			elapsed = ms(*result.ElapsedMS)
		}
		row := []string{
			rep.ShowID, snap.SHA256, ms(rep.AsOfMS), result.Origin.ID, result.Origin.Speaker,
			result.Origin.Language, ms(result.Origin.AtMS), result.Demand.ID, result.Demand.Target,
			ms(result.Demand.BudgetMS), result.Status, elapsed, result.SelectedID,
		}
		for i := 0; i < 2; i++ {
			if i >= len(result.Chain) {
				row = append(row, make([]string, 12)...)
				continue
			}
			step := result.Chain[i]
			row = append(row, step.ID, step.ParentID, step.Booth, step.From, step.To, step.WindowID,
				ms(step.ReadyMS), ms(step.HeardMS), ms(step.VoicedMS), ms(step.WaitMS), ms(step.WorkMS), ms(step.LatencyMS))
		}
		if err := writer.Write(append(row, string(encoded))); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func ms(n int64) string {
	return strconv.FormatInt(n, 10)
}
