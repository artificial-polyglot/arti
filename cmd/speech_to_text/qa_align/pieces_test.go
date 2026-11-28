package qa_align

import (
	"math"
	"testing"

	"github.com/artificial-polyglot/arti/db"
)

func near(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

// TestCutWithGaps uses the phrases of ACT 24:10 in P2LBEBTI, which has one gap over GapPieceSec.
func TestCutWithGaps(t *testing.T) {
	phrases := []piece{{97.25, 99.89, "a"}, {100.83, 103.87, "b"}, {104.97, 110.23, "c"}, {110.77, 116.67, "d"}}
	got := cutWithGaps(97.25, 116.67, phrases)
	want := []piece{{97.25, 100.36, "a"}, {100.36, 103.87, "b"}, {103.87, 104.97, ""}, {104.97, 110.50, "c"}, {110.50, 116.67, "d"}}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if !near(got[i].BeginTS, want[i].BeginTS) || !near(got[i].EndTS, want[i].EndTS) || got[i].Text != want[i].Text {
			t.Errorf("piece %d: got %v, want %v", i, got[i], want[i])
		}
	}
	if phrases[1].BeginTS != 100.83 {
		t.Error("cutWithGaps changed its input")
	}
}

func TestCutWithGapsCoversVerse(t *testing.T) {
	got := cutWithGaps(9.5, 13.0, []piece{{10, 11, "a"}, {11, 12, "b"}})
	if len(got) != 2 || got[0].BeginTS != 9.5 || got[0].EndTS != 11 || got[1].BeginTS != 11 || got[1].EndTS != 13.0 {
		t.Errorf("pieces should run from the verse begin to its end, got %v", got)
	}
	if len(cutWithGaps(0, 1, nil)) != 0 {
		t.Error("no phrases should give no pieces")
	}
}

func TestVersePieces(t *testing.T) {
	verses := []db.Audio{
		{ScriptId: 1, VerseStr: "1", BeginTS: 0, EndTS: 4, Text: "a b"},
		{ScriptId: 2, VerseStr: "2", BeginTS: 4, EndTS: 6, Text: "c"}, // no phrases: whole verse
	}
	phrases := map[int64][]piece{1: {{0, 2, "a"}, {2.2, 4, "b"}}}
	clips := versePieces(verses, phrases)
	if len(clips) != 3 {
		t.Fatalf("expected 3 clips, got %d", len(clips))
	}
	if clips[0].ScriptId != 1 || clips[0].Text != "a" || clips[0].EndTS != 2.1 || clips[1].BeginTS != 2.1 || clips[1].Text != "b" {
		t.Errorf("verse 1 pieces wrong: %+v %+v", clips[0], clips[1])
	}
	if clips[1].VerseStr != "1" {
		t.Error("a piece should keep its verse's fields")
	}
	if clips[2].ScriptId != 2 || clips[2].Text != "c" || clips[2].BeginTS != 4 || clips[2].EndTS != 6 {
		t.Errorf("verse 2 should be whole: %+v", clips[2])
	}
	groups := groupByVerse(clips)
	if len(groups) != 2 || len(groups[0]) != 2 || len(groups[1]) != 1 {
		t.Errorf("expected groups of 2 and 1, got %v", groups)
	}
	if len(groupByVerse(nil)) != 0 {
		t.Error("no clips should give no groups")
	}
}

func TestMergePieceResults(t *testing.T) {
	clips := []db.Audio{{BeginTS: 10}, {BeginTS: 12}, {BeginTS: 13.5}}
	results := []QAAlignResult{
		{Transcript: "ab ", Alignment: []CharResult{{Char: "a", Start: 0.1, End: 0.2}, {Char: "b", Start: 0.3, End: 0.4}}},
		{Transcript: " ", Alignment: nil}, // a gap where nothing was said
		{Transcript: "c", Alignment: []CharResult{{Char: "c", Start: 0.5, End: 0.6}}},
	}
	merged := mergePieceResults(10, clips, results)
	if merged.Transcript != "ab c" {
		t.Errorf("transcript %q, want %q", merged.Transcript, "ab c")
	}
	if len(merged.Alignment) != 3 || !near(merged.Alignment[1].Start, 0.3) || !near(merged.Alignment[2].Start, 4.0) ||
		!near(merged.Alignment[2].End, 4.1) {
		t.Errorf("char times should be relative to the verse: %+v", merged.Alignment)
	}
	whole := mergePieceResults(10, clips[:1], results[:1])
	if whole.Transcript != "ab" || !near(whole.Alignment[0].Start, 0.1) {
		t.Errorf("a whole verse should be unchanged: %+v", whole)
	}
}

func TestMergeTranscriptChars(t *testing.T) {
	clips := []db.Audio{{BeginTS: 10}, {BeginTS: 12}, {BeginTS: 13.5}}
	results := []QAAlignResult{
		{Transcript: "a b", TranscriptChars: []CharResult{{Char: "a", Start: 0.1, End: 0.2},
			{Char: " ", Start: 0.2, End: 0.3}, {Char: "b", Start: 0.3, End: 0.4}}},
		{Transcript: " "}, // a gap where nothing was said
		{Transcript: "c", TranscriptChars: []CharResult{{Char: "c", Start: 0.5, End: 0.6, Score: -0.1}}},
	}
	merged := mergePieceResults(10, clips, results)
	var text string
	for _, c := range merged.TranscriptChars {
		text += c.Char
	}
	if text != merged.Transcript || text != "a b c" {
		t.Fatalf("transcript chars %q should join to the transcript %q", text, merged.Transcript)
	}
	join, c := merged.TranscriptChars[3], merged.TranscriptChars[4]
	if !near(join.Start, 0.4) || !near(join.End, 4.0) || join.Score != 0 {
		t.Errorf("the joining space should span the gap between the pieces: %+v", join)
	}
	if !near(c.Start, 4.0) || !near(c.End, 4.1) || c.Score != -0.1 {
		t.Errorf("char times should be relative to the verse: %+v", c)
	}
}

func TestAlignToWordsAcrossPieces(t *testing.T) {
	// Two pieces of one verse, merged, then aligned to the verse's words as a whole verse would be.
	clips := []db.Audio{{BeginTS: 20}, {BeginTS: 21}}
	results := []QAAlignResult{
		{Alignment: []CharResult{{Char: "a", Start: 0.1, End: 0.2}, {Char: "b", Start: 0.2, End: 0.3}}},
		{Alignment: []CharResult{{Char: "c", Start: 0.4, End: 0.5}}},
	}
	merged := mergePieceResults(20, clips, results)
	words := []wordRecord{{wordID: 1, word: "ab"}, {wordID: 2, word: "c"}}
	got := alignToWords(merged.Alignment, words, 20)
	if len(got) != 2 || len(got[1]) != 1 || !near(got[0][0].Begin, 20.1) || !near(got[1][0].Begin, 21.4) {
		t.Errorf("word times should be chapter times: %+v", got)
	}
}
