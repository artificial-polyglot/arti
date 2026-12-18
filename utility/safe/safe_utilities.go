package safe

import (
	"unicode"
)

// DigitValue returns the value 0-9 of a decimal digit (Unicode category Nd) in any
// script, e.g. Arabic-Indic, Devanagari or Bengali digits. Nd digits come in
// contiguous runs of ten starting at zero, so the value is the distance back to
// the start of the run. (Runs that directly abut another run, as in the
// mathematical digits U+1D7CE onward, are not distinguished; they are never used
// for verse numbers.)
func DigitValue(r rune) (int, bool) {
	if !unicode.IsDigit(r) {
		return 0, false
	}
	v := 0
	for v < 9 && unicode.IsDigit(r-rune(v)-1) {
		v++
	}
	return v, true
}

// SafeVerseNum returns the numeric value of the leading decimal digits of a string,
// in any script, ignoring everything from the first non-digit on, without error.
func SafeVerseNum(number string) int {
	num := 0
	for _, chr := range number {
		d, ok := DigitValue(chr)
		if !ok {
			break
		}
		num = num*10 + d
	}
	return num
}

// SafeStringJoin joins texts, keeping the white space already in them, and adding a space between
// two pieces only where neither has one: not before closing punctuation, such as a period or a
// closing quote, and not after opening punctuation. Empty pieces are skipped.
func SafeStringJoin(texts []string) string {
	if len(texts) == 0 {
		return ""
	}
	if len(texts) == 1 {
		return texts[0]
	}
	var openPunctMap = map[rune]bool{'(': true, '[': true,
		'\u2018': true, // opening single quote mark
		'\u201C': true, // opening double quote
		'\u2039': true, // something like <
		'\u00AB': true, // something like <<
	}
	var endPunctMap = map[rune]bool{'?': true, '.': true, ',': true, ':': true, ';': true, ')': true, ']': true,
		'\u2019': true, // closing single quote mark
		'\u201D': true, // closing double quote
		'\u201E': true, // closing low double quote
		'\u203A': true, // something like >
		'\u00BB': true, // something like >>
	}
	var result []rune
	var lastIsAlpha = false
	for _, txt := range texts {
		sc := []rune(txt)
		if len(sc) == 0 {
			continue // an empty piece adds nothing, and has no first or last char
		}
		_, isEndPunct := endPunctMap[sc[0]]
		beginSpace := unicode.IsSpace(sc[0]) || isEndPunct
		if lastIsAlpha && !beginSpace {
			result = append(result, ' ')
		}
		result = append(result, sc...)
		lastChar := sc[len(sc)-1]
		_, isOpenPunct := openPunctMap[lastChar]
		lastIsAlpha = !(unicode.IsSpace(lastChar) || isOpenPunct)
	}
	return string(result)
}
