package webui

import (
	"html/template"
	"io"

	"languagerelay/internal/notebook"
	"languagerelay/internal/replay"
)

type Briefing struct {
	Report replay.Report
	SHA256 string
	Notes  []notebook.Note
}

func readableStatus(value string) string {
	switch value {
	case replay.Covered:
		return "译语已达标"
	case replay.Late:
		return "译通但超时"
	case replay.Broken:
		return "存在断点"
	case replay.Missing:
		return "尚未观察到"
	case replay.Unconfirmed:
		return "待确认听源"
	default:
		return value
	}
}

func noteState(value string) string {
	if value == "resolved" {
		return "已复核"
	}
	return "待复核"
}

var printable = template.Must(template.New("briefing.html").Funcs(template.FuncMap{
	"status": readableStatus, "noteState": noteState,
}).ParseFS(files, "pages/briefing.html"))

func PrintBriefing(w io.Writer, doc Briefing) error {
	return printable.Execute(w, doc)
}
