package core

import (
	"context"
	"testing"
)

func tokensOf(t *testing.T, text string) []wordToken {
	tokens, status := tokenizeScriptText(context.Background(), text)
	if status != nil {
		t.Fatalf("tokenizeScriptText(%q) returned unexpected error: %+v", text, status)
	}
	return tokens
}

func assertTokens(t *testing.T, text string, want [][2]string) {
	t.Helper()
	tokens := tokensOf(t, text)
	if len(tokens) != len(want) {
		t.Fatalf("tokenizeScriptText(%q) = %d tokens, want %d\ngot:  %v\nwant: %v",
			text, len(tokens), len(want), tokens, want)
	}
	for i, tok := range tokens {
		if tok.ttype != want[i][0] || string(tok.text) != want[i][1] {
			t.Errorf("token %d = {%s %q}, want {%s %q}", i, tok.ttype, string(tok.text), want[i][0], want[i][1])
		}
	}
}

func TestTokenizeCombiningMark(t *testing.T) {
	// U+09CD BENGALI SIGN VIRAMA (Mn) joins ক and ষ into a single conjunct/word.
	// unicode.IsLetter is false for it, so the old rune-by-rune parser split this
	// into three tokens: W("ক"), P(virama), W("ষ").
	assertTokens(t, "ক্ষ", [][2]string{
		{`W`, "ক্ষ"},
	})
}

func TestTokenizeMidWordPunctuation(t *testing.T) {
	assertTokens(t, `Rebeka's "well-known"`, [][2]string{
		{`W`, `Rebeka's`},
		{`S`, ` `},
		{`P`, `"`},
		{`W`, `well-known`},
		{`P`, `"`},
	})
}

func TestTokenizeTrailingPunctuationNotJoined(t *testing.T) {
	// A trailing apostrophe followed by more punctuation should not be absorbed
	// into the word - only a following letter/number joins mid-word punctuation.
	assertTokens(t, `ba, ba`, [][2]string{
		{`W`, `ba`},
		{`P`, `,`},
		{`S`, ` `},
		{`W`, `ba`},
	})
}

func TestTokenizeVerseNumber(t *testing.T) {
	tokens := tokensOf(t, `{3} In the beginning`)
	if tokens[0].ttype != `V` || string(tokens[0].text) != `{3}` || tokens[0].verseNum != 3 {
		t.Errorf("got %+v, want V token {3} with verseNum 3", tokens[0])
	}
}

func TestTokenizeVerseRangeHyphen(t *testing.T) {
	tokens := tokensOf(t, `{11}-{12} text`)
	if tokens[0].ttype != `V` || string(tokens[0].text) != `{11}-{12}` || tokens[0].verseNum != 12 {
		t.Errorf("got %+v, want V token {11}-{12} with verseNum 12", tokens[0])
	}
}

func TestTokenizeVerseRangeWithinBraces(t *testing.T) {
	tokens := tokensOf(t, `{10-11} text`)
	if tokens[0].ttype != `V` || string(tokens[0].text) != `{10-11}` || tokens[0].verseNum != 11 {
		t.Errorf("got %+v, want V token {10-11} with verseNum 11", tokens[0])
	}
}

func TestTokenizeVerseRangeUnderscore(t *testing.T) {
	tokens := tokensOf(t, `{11}_{12} text`)
	if tokens[0].ttype != `V` || string(tokens[0].text) != `{11}_{12}` || tokens[0].verseNum != 12 {
		t.Errorf("got %+v, want V token {11}_{12} with verseNum 12", tokens[0])
	}
}

func TestTokenizeMalformedVerseNumberStopsRun(t *testing.T) {
	tests := []string{
		`{3 text`,    // unterminated, missing '}'
		`{3}-x text`, // range separator not followed by '{'
		`{3}_`,       // truncated at end of text
	}
	for _, text := range tests {
		tokens, status := tokenizeScriptText(context.Background(), text)
		if status == nil {
			t.Errorf("tokenizeScriptText(%q) = %v, want an error that stops the run", text, tokens)
		}
	}
}

func TestTokenizeNormalizesToNFC(t *testing.T) {
	// U+0958 DEVANAGARI LETTER QA is a composition exclusion: NFC turns it into
	// U+0915 U+093C, which is what the MMS vocabulary contains.
	assertTokens(t, "क़", [][2]string{
		{`W`, "क़"},
	})
}

func TestTokenizeJoinersRemoved(t *testing.T) {
	// ZWNJ mid-word, and ZWJ as the last rune of a word (Malayalam chillu style), are
	// removed: they are not heard, so a transcript never has them. The word stays whole.
	assertTokens(t, "a‌b c‍ d", [][2]string{
		{`W`, "ab"}, {`S`, ` `}, {`W`, "c"}, {`S`, ` `}, {`W`, `d`},
	})
}

func TestTokenizeZeroWidthSpaceSeparatesWords(t *testing.T) {
	assertTokens(t, "ab​cd", [][2]string{
		{`W`, `ab`}, {`S`, "​"}, {`W`, `cd`},
	})
}

func TestTokenizeIgnorableFormatCharsDropped(t *testing.T) {
	// LRM, soft hyphen and BOM disappear; they must not split or enter a word
	assertTokens(t, "\uFEFFab‎­cd", [][2]string{
		{`W`, `abcd`},
	})
}

func TestTokenizeVerseNumberNativeDigits(t *testing.T) {
	// Arabic-Indic digits 1 2 and Devanagari digits 3 4
	tokens := tokensOf(t, "{١٢} x {३४} y")
	if tokens[0].ttype != `V` || tokens[0].verseNum != 12 {
		t.Errorf("got %+v, want V token with verseNum 12", tokens[0])
	}
	if tokens[4].ttype != `V` || tokens[4].verseNum != 34 {
		t.Errorf("got %+v, want V token with verseNum 34", tokens[4])
	}
}

func TestParseDigits(t *testing.T) {
	cases := map[string]int{"7": 7, "042": 42, "১৯": 19, "࿩": -1, "": -1, "6a": -1}
	for in, want := range cases {
		got, ok := parseDigits(in)
		if want < 0 && ok || want >= 0 && (!ok || got != want) {
			t.Errorf("parseDigits(%q) = %d, %v; want %d", in, got, ok, want)
		}
	}
}

func TestTokenizePipeAsPalochka(t *testing.T) {
	// Caucasian Cyrillic orthographies often type palochka Ӏ as '|'.
	assertTokens(t, "к|алам ||", [][2]string{
		{`W`, "кӀалам"},
		{`S`, ` `},
		{`P`, `|`},
		{`P`, `|`},
	})
	assertTokens(t, "|аьла", [][2]string{{`W`, "Ӏаьла"}})
}

func TestTokenizePipeAsClick(t *testing.T) {
	// Khoisan Latin orthographies type the clicks ǀ and ǁ as '|' and '||'.
	assertTokens(t, "|ae ||kxʼà", [][2]string{
		{`W`, "ǀae"},
		{`S`, ` `},
		{`W`, "ǁkxʼà"},
	})
}

func TestTokenizePipeAsPunctuation(t *testing.T) {
	assertTokens(t, "a | 12|", [][2]string{
		{`W`, "a"},
		{`S`, ` `},
		{`P`, `|`},
		{`S`, ` `},
		{`W`, "12"},
		{`P`, `|`},
	})
}
