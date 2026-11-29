package compare_rpt

import (
	"html"
	"strconv"
	"strings"

	"github.com/artificial-polyglot/arti/db"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/sergi/go-diff/diffmatchpatch"
)

// Karaoke highlighting for the compare report.  Every char of the filtered ASR transcript that the
// report shows gets the time it is heard, taken from transcript_chars_qa_align (qa_align.py's greedy
// frames).  The equal and inserted chars of the text/ASR diff carry those times; deleted chars have
// none, and the page marks them skipped when the playhead reaches the next timed char.

type timedChar struct {
	char    string
	beginTS float64
}

// selectTranscriptChars reads transcript_chars_qa_align, keyed by script_id.  A database aligned
// before the table existed returns an empty map, and the report is written without karaoke.
func selectTranscriptChars(conn db.DBAdapter) (map[int64][]timedChar, *log.Status) {
	result := make(map[int64][]timedChar)
	var count int
	err := conn.DB.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'transcript_chars_qa_align'`).Scan(&count)
	if err != nil {
		return result, log.Error(conn.Ctx, 500, err, "Error checking for transcript_chars_qa_align")
	}
	if count == 0 {
		log.Warn(conn.Ctx, "transcript_chars_qa_align is missing, the compare report has no karaoke")
		return result, nil
	}
	rows, err := conn.DB.Query(`SELECT script_id, char, begin_ts FROM transcript_chars_qa_align ORDER BY script_id, seq`)
	if err != nil {
		return result, log.Error(conn.Ctx, 500, err, "Error selecting transcript_chars_qa_align")
	}
	defer func() {
		if err2 := rows.Close(); err2 != nil {
			log.Warn(conn.Ctx, `Error closing`, "selectTranscriptChars stmt", err2)
		}
	}()
	for rows.Next() {
		var scriptId int64
		var tc timedChar
		if err = rows.Scan(&scriptId, &tc.char, &tc.beginTS); err != nil {
			return result, log.Error(conn.Ctx, 500, err, "Error scanning transcript_chars_qa_align")
		}
		result[scriptId] = append(result[scriptId], tc)
	}
	return result, nil
}

// asrTimes returns the begin time of each rune of the trimmed asr text.  The raw transcript chars
// are diffed against asr, which the filters may have changed and which was made NFC: equal runes keep
// their times, and runes the filters (or NFC) added are interpolated between their neighbours.  Times
// are clamped to the play range and never decrease.  It returns nil when nothing can be timed.
func asrTimes(raw []timedChar, asr string, playBegin, playEnd float64) []float64 {
	if len(raw) == 0 {
		return nil
	}
	var rawRunes []rune
	var rawTimes []float64
	for _, tc := range raw {
		for _, r := range tc.char {
			rawRunes = append(rawRunes, r)
			rawTimes = append(rawTimes, tc.beginTS)
		}
	}
	asrRunes := []rune(strings.TrimSpace(asr))
	times := make([]float64, len(asrRunes))
	known := make([]bool, len(asrRunes))
	i, j := 0, 0 // i indexes rawRunes, j indexes asrRunes
	dmp := diffmatchpatch.New()
	diffs := dmp.DiffMainRunes(rawRunes, asrRunes, false)
	anyKnown := false
	for _, df := range diffs {
		n := len([]rune(df.Text))
		switch df.Type {
		case diffmatchpatch.DiffEqual:
			for k := 0; k < n; k++ {
				times[j] = rawTimes[i]
				known[j] = true
				i++
				j++
			}
			anyKnown = anyKnown || n > 0
		case diffmatchpatch.DiffDelete:
			i += n
		case diffmatchpatch.DiffInsert:
			j += n
		}
	}
	if !anyKnown {
		return nil
	}
	fillUnknown(times, known, playBegin, playEnd)
	last := playBegin
	for k := range times {
		t := times[k]
		if playEnd > playBegin {
			t = min(max(t, playBegin), playEnd)
		}
		t = max(t, last)
		times[k] = t
		last = t
	}
	return times
}

// fillUnknown interpolates each run of unknown times between the known times around it.  A run at
// the start or end shares the space up to the play range's edge.
func fillUnknown(times []float64, known []bool, playBegin, playEnd float64) {
	n := len(times)
	for k := 0; k < n; {
		if known[k] {
			k++
			continue
		}
		end := k
		for end < n && !known[end] {
			end++
		}
		var before, after float64
		if k > 0 {
			before = times[k-1]
		} else {
			before = min(playBegin, times[end])
		}
		if end < n {
			after = times[end]
		} else {
			after = max(playEnd, before)
		}
		steps := float64(end - k + 1)
		for m := k; m < end; m++ {
			times[m] = before + (after-before)*float64(m-k+1)/steps
		}
		k = end
	}
}

// karaokeHTML renders the text/ASR diff like DiffPrettyHtml, but with each equal and inserted char in
// its own span carrying the time it is heard.  times is from asrTimes for the same asr text.
func karaokeHTML(diffs []diffmatchpatch.Diff, times []float64) string {
	var b strings.Builder
	j := 0
	timedSpans := func(text string) {
		for _, r := range text {
			b.WriteString(`<span data-t="`)
			if j < len(times) {
				b.WriteString(strconv.FormatFloat(times[j], 'f', 2, 64))
			}
			b.WriteString(`">`)
			b.WriteString(escapeChar(r))
			b.WriteString(`</span>`)
			j++
		}
	}
	for _, df := range diffs {
		switch df.Type {
		case diffmatchpatch.DiffInsert:
			b.WriteString(`<ins style="background:#e6ffe6;">`)
			timedSpans(df.Text)
			b.WriteString(`</ins>`)
		case diffmatchpatch.DiffDelete:
			b.WriteString(`<del style="background:#ffe6e6;">`)
			for _, r := range df.Text {
				b.WriteString(escapeChar(r))
			}
			b.WriteString(`</del>`)
		case diffmatchpatch.DiffEqual:
			b.WriteString(`<span>`)
			timedSpans(df.Text)
			b.WriteString(`</span>`)
		}
	}
	return b.String()
}

func escapeChar(r rune) string {
	if r == '\n' {
		return "&para;<br>"
	}
	return html.EscapeString(string(r))
}

// karaokeFor returns the karaoke HTML for a verse, or "" when its transcript chars cannot be timed.  diffs must be
// diff.DiffMatchPatch(text, asr), whose asr side is the trimmed asr text that asrTimes times.
func karaokeFor(diffs []diffmatchpatch.Diff, raw []timedChar, asr string, playBegin, playEnd float64) string {
	times := asrTimes(raw, asr, playBegin, playEnd)
	if times == nil {
		return ""
	}
	var asrLen int
	for _, df := range diffs {
		if df.Type != diffmatchpatch.DiffDelete {
			asrLen += len([]rune(df.Text))
		}
	}
	if asrLen != len(times) {
		return "" // the diff does not cover the same asr text; leave the plain diff
	}
	return karaokeHTML(diffs, times)
}
