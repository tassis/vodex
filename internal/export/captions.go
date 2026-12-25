package export

import (
	"fmt"
	"html"
	"io"
	"math"
	"strings"

	"yt-marker/internal/domain"
)

func vttTime(ms int64) string {
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

func WriteVTT(w io.Writer, cues []domain.Cue) {
	fmt.Fprint(w, "WEBVTT\n\n")
	for _, q := range cues {
		start := int64(math.Round(q.Start * 1000))
		end := max(start+1, int64(math.Round(q.End*1000)))
		fmt.Fprintf(w, "%s --> %s\n%s\n\n", vttTime(start), vttTime(end), html.EscapeString(strings.Join(strings.Fields(q.Text), " ")))
	}
}
