package evidence

import (
	"encoding/csv"
	"io"
	"strings"

	"languagerelay/internal/replay"
)

func summaryText(value string) string {
	if start := strings.TrimSpace(value); len(start) != 0 && strings.ContainsRune("=+-@", rune(start[0])) {
		return "'" + value
	}
	return value
}

func WriteReviewCSV(output io.Writer, report replay.Report, sha string) error {
	writer := csv.NewWriter(output)
	err := writer.Write([]string{
		"show_id", "snapshot_sha256", "as_of_ms", "segment_id", "speaker", "source_language",
		"demand_id", "target_language", "status", "selected_output", "completed_ms",
		"budget_ms", "elapsed_ms", "observed_candidates", "rejected_candidates",
	})
	if err != nil {
		return err
	}
	for _, item := range report.Results {
		if err := writer.Write(reviewRow(report, item, sha)); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func reviewRow(report replay.Report, item replay.Result, sha string) []string {
	var rejected []string
	for _, candidate := range item.Candidates {
		if candidate.Fault != nil {
			rejected = append(rejected, candidate.ID+"("+candidate.Fault.Code+")")
		}
	}
	finish := ""
	if len(item.Chain) != 0 {
		finish = ms(item.Chain[len(item.Chain)-1].VoicedMS)
	}
	elapsed := ""
	if item.ElapsedMS != nil {
		elapsed = ms(*item.ElapsedMS)
	}
	return []string{
		report.ShowID, sha, ms(report.AsOfMS), item.Origin.ID, summaryText(item.Origin.Speaker),
		item.Origin.Language, item.Demand.ID, item.Demand.Target, item.Status, item.SelectedID,
		finish, ms(item.Demand.BudgetMS), elapsed, ms(int64(len(item.Candidates))), strings.Join(rejected, "; "),
	}
}
