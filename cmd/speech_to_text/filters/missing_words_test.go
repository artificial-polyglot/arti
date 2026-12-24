package filters

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/artificial-polyglot/arti/generic"
)

// missingFixture is from N1SKNSEC run 00003, after fixBoundaries: the 7 verses of the known errors
// in N1SKNSEC_Audio_Errors.csv, the 9 verses with a doubtful missing word, the 3 verses where
// Antipas is missing, and a chapter heading.  Each word keeps one char, with the mean qa_align score.
type missingFixture struct {
	MMSScores map[int64]float64
	Verses    []generic.Verse2
}

func readMissingFixture(t *testing.T) missingFixture {
	var fx missingFixture
	b, err := os.ReadFile("testdata/n1sknsec_00003_missing.json_test")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &fx); err != nil {
		t.Fatal(err)
	}
	return fx
}

func TestFindMissingWordsN1SKNSEC(t *testing.T) {
	fx := readMissingFixture(t)
	missing := findMissingWords(fx.Verses, fx.MMSScores)
	found := make(map[string][]MissingWord) // a word can be in a verse more than once
	for _, m := range missing {
		key := refString(m.LineRef) + " " + strings.ToLower(m.Text)
		found[key] = append(found[key], m)
		if hasDigit(m.Text) {
			t.Errorf("%s: a number was reported: %s", refString(m.LineRef), m.Text)
		}
	}
	known := map[string]string{
		"MAT 16:10": "bu og",
		"MAT 21:33": "inongogoy og len pononggiꞌ kini ongon ok solokotow nog gapuꞌ lupaꞌ nong mimula anggul",
		"MRK 2:22":  "bogu",
		"LUK 14:11": "nong",
		"2CO 7:12":  "bagun motampal diyon diniyu",
		"1TH 2:9":   "mga pigilugan",
		"1PE 2:4":   "lolayun",
		"MAT 14:1":  "antipas",
		"MRK 6:14":  "antipas",
		"LUK 9:7":   "antipas",
	}
	for ref, words := range known {
		for _, wd := range strings.Fields(words) {
			ms := found[ref+" "+wd]
			if len(ms) == 0 {
				t.Errorf("%s %s: not reported as missing", ref, wd)
			}
			for _, m := range ms {
				if !m.Confirmed {
					t.Errorf("%s %s: %s", ref, wd, m.Reason())
				}
			}
		}
	}
	for _, key := range []string{"MAT 16:10 dakol", "MAT 21:33 poglogekan"} {
		if _, ok := found[key]; ok {
			t.Errorf("%s: a partly missing word was reported", key)
		}
	}
	doubtful := []string{"LUK 3:9 sopantun", "JHN 17:1 u", "ACT 13:33 sura", "ROM 1:1 sog", "ROM 12:20 bu",
		"2CO 1:2 ta", "EPH 1:2 ta", "1TH 3:11 ta", "2TI 1:1 ta"}
	count := 0
	for _, m := range missing {
		if !m.Confirmed {
			count++
		}
	}
	if count != len(doubtful) {
		t.Errorf("expected %d doubtful words, got %d", len(doubtful), count)
	}
	for _, key := range doubtful {
		doubt := false
		for _, m := range found[key] {
			doubt = doubt || !m.Confirmed
		}
		if !doubt {
			t.Errorf("%s: expected doubtful, got %+v", key, found[key])
		}
	}
}

func TestFindMissingWordsSynthetic(t *testing.T) {
	text := "aaaa bbbb cccc dddd 12"
	vs := generic.Verse2{ScriptId: 1}
	for i, wd := range strings.Fields(text) {
		vs.Words = append(vs.Words, generic.Word2{WordId: int64(i + 1), Text: wd,
			Chars: []generic.Char2{{FAScore: 0.0}}})
	}
	mms := map[int64]float64{1: 1.0, 2: 0.01, 3: 0.9, 4: 0.0, 5: 0.0}
	cases := []struct {
		name string
		asr  string
		want map[string]bool // missing word and whether it is confirmed
	}{
		{"nothing missing", "aaaa bbbb cccc dddd", map[string]bool{}},
		{"missing from audio", "aaaa cccc dddd", map[string]bool{"bbbb": true}},
		{"base model heard it", "aaaa bbbb dddd", map[string]bool{"cccc": false}},
		{"partly missing", "aaaa bb cccc dddd", map[string]bool{}},
		{"joined to next word", "aaaa bbbbcccc dddd", map[string]bool{}},
		{"two words", "aaaa dddd", map[string]bool{"bbbb": true, "cccc": false}},
	}
	for _, c := range cases {
		vs.ASRText = c.asr
		missing := findMissingWords([]generic.Verse2{vs}, mms)
		got := make(map[string]bool)
		for _, m := range missing {
			got[m.Text] = m.Confirmed
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
			continue
		}
		for wd, conf := range c.want {
			if g, ok := got[wd]; !ok || g != conf {
				t.Errorf("%s: got %v, want %v", c.name, got, c.want)
			}
		}
	}
}

func TestRestoreWords(t *testing.T) {
	text := "aaaa bbbb cccc dddd"
	vs := generic.Verse2{ScriptId: 1}
	for i, wd := range strings.Fields(text) {
		vs.Words = append(vs.Words, generic.Word2{WordId: int64(i + 1), Text: wd})
	}
	// bbbb is confirmed missing; aaaa, cccc and dddd were heard by the base model
	mms := map[int64]float64{1: 0.9, 2: 0.01, 3: 0.9, 4: 0.9}
	cases := []struct{ name, asr, want string }{
		{"nothing missing", "aaaa bbbb cccc dddd", "aaaa bbbb cccc dddd"},
		{"confirmed stays missing", "aaaa cccc dddd", "aaaa cccc dddd"},
		{"heard word restored", "aaaa bbbb dddd", "aaaa bbbb cccc dddd"},
		{"two words, one restored", "aaaa dddd", "aaaa cccc dddd"},
		{"first word restored", "bbbb cccc dddd", "aaaa bbbb cccc dddd"},
		{"last word restored", "aaaa bbbb cccc", "aaaa bbbb cccc dddd"},
		{"written as other letters", "aaaa bbbb xy dddd", "aaaa bbbb cccc xy dddd"},
		{"partly missing is kept", "aaaa bbbb cc dddd", "aaaa bbbb cc dddd"},
	}
	for _, c := range cases {
		vs.ASRText = c.asr
		verses := []generic.Verse2{vs}
		result := restoreWords(verses, findMissingWords(verses, mms))
		if result[0].ASRText != c.want {
			t.Errorf("%s: got %q, want %q", c.name, result[0].ASRText, c.want)
		}
		if verses[0].ASRText != c.asr {
			t.Errorf("%s: the input verses were changed", c.name)
		}
	}
}

// TestRestoreWordsN1SKNSEC checks that each doubtful word is put back into its transcript, in the order
// of the text, and that nothing else in the transcript changes.  It does not run findMissingWords again
// on the result: the letters of a restored word can match those of a confirmed word before it, as "bu"
// in ROM 12:20 matches letters of "Bilaꞌ ginutom", so the words found the second time can differ.
func TestRestoreWordsN1SKNSEC(t *testing.T) {
	fx := readMissingFixture(t)
	missing := findMissingWords(fx.Verses, fx.MMSScores)
	doubtful := make(map[int64][]string) // by script id
	restored := 0
	for _, m := range missing {
		if !m.Confirmed {
			doubtful[m.ScriptId] = append(doubtful[m.ScriptId], strings.ToLower(m.Text))
			restored++
		}
	}
	if restored == 0 {
		t.Fatal("the fixture has no words to restore; do its JSON names match generic.Verse2?")
	}
	for i, vs := range restoreWords(fx.Verses, missing) {
		before := strings.Fields(fx.Verses[i].ASRText)
		var added []string
		k := 0
		for _, wd := range strings.Fields(vs.ASRText) {
			if k < len(before) && wd == before[k] {
				k++
			} else {
				added = append(added, wd)
			}
		}
		if k != len(before) || !slices.Equal(added, doubtful[vs.ScriptId]) {
			t.Errorf("%s: added %v, want %v\nbefore: %s\nafter:  %s", refString(vs.LineRef), added,
				doubtful[vs.ScriptId], fx.Verses[i].ASRText, vs.ASRText)
		}
	}
	t.Logf("%d confirmed, %d restored", len(missing)-restored, restored)
}
