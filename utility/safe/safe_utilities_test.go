package safe

import "testing"

func TestSafeVerseNum(t *testing.T) {
	cases := map[string]int{
		"12":  12,
		"6a":  6,
		"3-4": 3,
		"":    0,
		"x":   0,
		"١٢":  12, // Arabic-Indic digits
		"३४":  34, // Devanagari digits
		"১৯b": 19, // Bengali digits, then a letter
	}
	for in, want := range cases {
		if got := SafeVerseNum(in); got != want {
			t.Errorf("SafeVerseNum(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestSafeStringJoin(t *testing.T) {
	cases := []struct {
		texts []string
		want  string
	}{
		{[]string{"In the beginning", "God"}, "In the beginning God"},
		{[]string{"In the beginning", "", "God"}, "In the beginning God"}, // empty piece is skipped
		{[]string{"", "God"}, "God"},
		{[]string{"God", ""}, "God"},
		{[]string{"", ""}, ""},
		{[]string{"He said", "."}, "He said."},   // no space before closing punctuation
		{[]string{"(", "selah", ")"}, "(selah)"}, // none after opening punctuation
		{[]string{"one ", "two"}, "one two"},     // existing space kept, none added
	}
	for _, c := range cases {
		if got := SafeStringJoin(c.texts); got != c.want {
			t.Errorf("SafeStringJoin(%q) = %q, want %q", c.texts, got, c.want)
		}
	}
}
