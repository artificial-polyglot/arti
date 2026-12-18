package generic

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/artificial-polyglot/arti/utility/diff"
)

// Pair is a verse's text (Base) and its transcript (Comp), with the differences between them, as
// the compare report shows them.
type Pair struct {
	Ref       VerseRef `json:"ref"`
	ScriptNum string   `json:"script_num"`
	AudioFile string   `json:"audio_file"`
	BeginTS   float64  `json:"begin_ts"`
	EndTS     float64  `json:"end_ts"`
	Base      PairText `json:"base"`
	Comp      PairText `json:"comp"`
	Text      PairDiff `json:"text"`
	Uroman    PairDiff `json:"uroman"`
	// KaraokeHTML is Text.HTML with each heard char timed for the compare report's karaoke; "" when
	// the transcript has no char times.  Not in the json, whose readers expect Text.HTML.
	KaraokeHTML string `json:"-"`
}

// PairText is one side of a Pair: its text and romanized text.
type PairText struct {
	ScriptId int64  `json:"script_id"`
	Text     string `json:"text"`
	Uroman   string `json:"uroman"`
}

// PairDiff is the differences between the two sides of a Pair, and the HTML that shows them.
type PairDiff struct {
	Diffs []diff.Diff `json:"diffs"`
	HTML  string      `json:"html"`
}

// Inserts returns the number of characters in the transcript that are not in the text. Headings
// (verse 0) count as none.
func (p *Pair) Inserts() int {
	var inserts int
	if p.Ref.VerseStr != "0" {
		for _, df := range p.Text.Diffs {
			if df.Type == diff.OpInsert {
				inserts += utf8.RuneCountInString(df.Text)
			}
		}
	}
	return inserts
}

// Deletes returns the number of characters in the text that are not in the transcript. Headings
// (verse 0) count as none.
func (p *Pair) Deletes() int {
	var deletes int
	if p.Ref.VerseStr != "0" {
		for _, df := range p.Text.Diffs {
			if df.Type == diff.OpDelete {
				deletes += utf8.RuneCountInString(df.Text)
			}
		}
	}
	return deletes
}

// LargestLength returns the longest run of contiguous non-equal chars: inserts,
// deletes and replaces next to each other, ended by any equal text. Spaces are
// not counted. A replace contributes the longer of its two sides.
func (p *Pair) LargestLength() int {
	var result, length int
	for _, df := range p.Text.Diffs {
		if df.Type == diff.OpEqual {
			length = 0
			continue
		}
		n := countNonSpace(df.Text)
		if df.Type == diff.OpReplace {
			n = max(n, countNonSpace(df.Replace))
		}
		length += n
		result = max(result, length)
	}
	return result
}

// countNonSpace returns the number of chars in s that are not white space.
func countNonSpace(s string) int {
	var n int
	for _, r := range s {
		if !unicode.IsSpace(r) {
			n++
		}
	}
	return n
}

// LargestLengthTest returns the longest run of inserted/deleted chars. A single
// equal char between changes does not break the run, and is not counted.
//
// Deprecated: nothing in Arti uses this; it is kept for now and may be removed.
func (p *Pair) LargestLengthTest() int {
	var result int
	var run strings.Builder
	endRun := func() {
		length := utf8.RuneCountInString(strings.TrimSpace(run.String()))
		if length > result {
			result = length
		}
		run.Reset()
	}
	for _, df := range p.Text.Diffs {
		if df.Type != diff.OpEqual {
			run.WriteString(df.Text)
		} else if utf8.RuneCountInString(df.Text) > 1 {
			endRun()
		}
	}
	endRun()
	return result
}

// ErrorPct returns inserts plus deletes as a percentage of the average romanized length of the two
// sides.
//
// Deprecated: nothing in Arti uses this; it is kept for now and may be removed.
func (p *Pair) ErrorPct(inserts int, deletes int) float64 {
	avgLen := float64(len(p.Base.Uroman)+len(p.Comp.Uroman)) / 2.0
	return float64((inserts+deletes)*100) / avgLen
}
