package compare_rpt

import (
	"strings"
	"testing"

	"github.com/artificial-polyglot/arti/utility/diff"
)

func chars(s string, start, step float64) []timedChar {
	var result []timedChar
	t := start
	for _, r := range s {
		result = append(result, timedChar{char: string(r), beginTS: t})
		t += step
	}
	return result
}

func TestAsrTimesUnfiltered(t *testing.T) {
	raw := chars("ab cd", 10.0, 0.1)
	times := asrTimes(raw, "ab cd", 9.0, 12.0)
	want := []float64{10.0, 10.1, 10.2, 10.3, 10.4}
	if len(times) != len(want) {
		t.Fatalf("got %v", times)
	}
	for i := range want {
		if d := times[i] - want[i]; d > 1e-9 || d < -1e-9 {
			t.Errorf("times[%d] = %v, want %v", i, times[i], want[i])
		}
	}
}

func TestAsrTimesFiltered(t *testing.T) {
	// a filter dropped "xx " and restored "zz " between "ab" and "cd"
	raw := chars("ab xx cd", 10.0, 0.1) // a=10.0 b=10.1 ' '=10.2 x x ' ' c=10.6 d=10.7
	times := asrTimes(raw, " ab zz cd ", 9.0, 12.0)
	if len(times) != len([]rune("ab zz cd")) {
		t.Fatalf("got %d times for %d runes", len(times), len("ab zz cd"))
	}
	for i := 1; i < len(times); i++ {
		if times[i] < times[i-1] {
			t.Errorf("times decrease at %d: %v", i, times)
		}
	}
	if times[0] != 10.0 || times[len(times)-1] < 10.7-1e-9 || times[len(times)-1] > 10.7+1e-9 {
		t.Errorf("ends not kept: %v", times)
	}
	if times[3] <= 10.2+1e-9 || times[4] >= 10.6-1e-9 {
		t.Errorf("restored chars not interpolated inside the gap: %v", times)
	}
}

func TestAsrTimesClampAndNone(t *testing.T) {
	if asrTimes(nil, "ab", 0, 1) != nil {
		t.Error("expected nil with no transcript chars")
	}
	if asrTimes(chars("xy", 1, 0.1), "ab", 0, 2) != nil {
		t.Error("expected nil with nothing in common")
	}
	times := asrTimes(chars("ab", 5.0, 1.0), "ab", 5.5, 5.8)
	if times[0] != 5.5 || times[1] != 5.8 {
		t.Errorf("not clamped: %v", times)
	}
}

func TestKaraokeHTML(t *testing.T) {
	text, asr := "ab cd", "ab xd"
	raw := chars(asr, 1.0, 0.25)
	diffs := diff.DiffMatchPatch(text, asr)
	got := karaokeFor(diffs, raw, asr, 0, 3)
	if got == "" {
		t.Fatal("no karaoke html")
	}
	if n := strings.Count(got, "data-t="); n != len(asr) {
		t.Errorf("%d timed spans, want %d: %s", n, len(asr), got)
	}
	if !strings.Contains(got, `<del style="background:#ffe6e6;">c</del>`) {
		t.Errorf("deleted char not plain: %s", got)
	}
	if !strings.Contains(got, `<ins style="background:#e6ffe6;"><span data-t="1.75">x</span></ins>`) {
		t.Errorf("inserted char not timed: %s", got)
	}
	plain := diff.DiffPrettyHtml(diffs)
	strip := func(s string) string {
		var b strings.Builder
		in := false
		for _, r := range s {
			switch {
			case r == '<':
				in = true
			case r == '>':
				in = false
			case !in:
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	if strip(got) != strip(plain) {
		t.Errorf("text differs from DiffPrettyHtml: %q vs %q", strip(got), strip(plain))
	}
}
