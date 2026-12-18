package core

import (
	"context"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/artificial-polyglot/arti/generic"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/utility/safe"
)

/**
WordParser reads text scripts from the script table and produces the words table.
It replaces an earlier rune-by-rune implementation (archived in
xxxtobedeleted/word_parser) that had two problems:

 1. Malformed input (e.g. a truncated or invalid verse marker) used to be logged
    and then silently ignored, leaving the finite state machine in a broken loop
    that kept consuming runes without emitting them. WordParser treats that as a
    fatal error: tokenizeScriptText returns it immediately and Parse aborts the
    run without inserting any words, instead of writing partial/wrong output.

 2. Unicode combining marks (category Mn, Mc, Me) - such as the vowel signs and
    viramas used in Bengali and other Indic scripts - are not IsLetter, so a rune
    by rune parse used to treat them as punctuation and split one word into a
    word/punctuation/word sequence. WordParser always glues a combining mark to
    whatever token is currently being built.

Output term types:
W Word: whole words, including internal hyphens/apostrophes and combining marks
P Punctuation: single punctuation characters
S Whitespace: a run of one or more whitespace characters
V Verse number: {n}, or a range such as {n-n}, {n}-{n}, or {n}_{n}, exactly as written

Some Vessel Text scripts (e.g. Kangri N2XNRPMS) also wrap proper names in curly
braces, such as {अब्राह़म}, to flag them for the narrator - a convention
unrelated to verse numbers. tokenizeScriptText only treats '{' as the start of
a verse marker when a digit immediately follows; otherwise the '{' is emitted
as ordinary punctuation and the following rune starts a new token normally.
*/

type wordToken struct {
	ttype    string
	text     []rune
	verseNum int // only meaningful when ttype == `V`: the last number in the marker
}

// WordParser splits scripts into words. read.WordParser reads the scripts from the database and
// stores the words; the web page calls WordDecodeScripts.
type WordParser struct {
	ctx          context.Context
	wordSeq      int
	lastScriptId int
	records      []generic.Word
}

// NewWordParser returns an empty WordParser.
func NewWordParser(ctx context.Context) WordParser {
	var w WordParser
	w.ctx = ctx
	return w
}

// WordDecodeScripts is the entry point for the WASM validator (core/validate.go), which has no
// database.  records are the scripts returned by USXDecodeBytes or USFMDecodeBytes; each gets the
// ScriptText and ScriptId that InsertScripts and SelectScripts would give it, and is then split
// into words as read.WordParser.Parse does.
func WordDecodeScripts(ctx context.Context, records []generic.Script) *log.Status {
	w := NewWordParser(ctx)
	for i := range records {
		records[i].ScriptText = safe.SafeStringJoin(records[i].ScriptTexts)
		records[i].ScriptId = i + 1
	}
	return w.ParseScripts(records)
}

// TakeWords returns the words added by ParseScripts, and clears them.
func (w *WordParser) TakeWords() []generic.Word {
	words := w.records
	w.records = nil
	return words
}

// ParseScripts splits each script's text into words, adding them to the words TakeWords returns.
func (w *WordParser) ParseScripts(records []generic.Script) *log.Status {
	var pipes, pipesUnmapped int
	for _, rec := range records {
		tokens, status2 := tokenizeScriptText(w.ctx, rec.ScriptText)
		if status2 != nil {
			return status2
		}
		pipes += strings.Count(rec.ScriptText, "|")
		var verseNum = rec.VerseNum
		for _, tok := range tokens {
			if tok.ttype == `V` {
				verseNum = tok.verseNum
			}
			if tok.ttype == `P` && tok.text[0] == '|' {
				pipesUnmapped++
			}
			status2 = w.addWord(rec.ScriptId, verseNum, tok.ttype, tok.text)
			if status2 != nil {
				return status2
			}
		}
	}
	if pipes > 0 {
		log.Info(w.ctx, "WordParser replaced", pipes-pipesUnmapped, "of", pipes, "'|' characters with Ӏ, ǀ or ǁ by context; the rest are punctuation")
	}
	return nil
}

func (w *WordParser) addWord(scriptId int, verseNum int, ttype string, text []rune) *log.Status {
	if w.lastScriptId != scriptId {
		w.lastScriptId = scriptId
		w.wordSeq = 0
	}
	w.wordSeq += 1
	if ttype == `` || len(text) == 0 {
		return log.ErrorNoErr(w.ctx, 500, "Apparent bug in WordParser.addWord: empty ttype or text for script_id:", scriptId)
	}
	var rec generic.Word
	rec.ScriptId = scriptId
	rec.WordSeq = w.wordSeq
	rec.VerseNum = verseNum
	rec.TType = ttype
	rec.Word = string(text)
	w.records = append(w.records, rec)
	return nil
}

// isCombiningMark reports whether r is a Unicode combining mark, i.e. a rune that
// is always rendered attached to the base rune before it (Mn: nonspacing, Mc:
// spacing combining, Me: enclosing). Such marks are never a word boundary by
// themselves - unicode.IsLetter(r) is false for them, so without this check they
// were being misclassified as punctuation.
func isCombiningMark(r rune) bool {
	return unicode.In(r, unicode.Mn, unicode.Mc, unicode.Me)
}

// mapPipes replaces an ASCII '|' that is typed in place of a letter, deciding
// from the letters around it, since texts for many languages pass through here:
//   - touching a Cyrillic letter, each '|' is palochka Ӏ (U+04C0), as typed in
//     Caucasian orthographies such as Avar or Chechen
//   - touching a Latin letter, '|' is the dental click ǀ (U+01C0) and '||' the
//     lateral click ǁ (U+01C1), as typed in Khoisan orthographies such as Naro
//   - otherwise, e.g. a '|' standing alone between spaces, it is left as is and
//     the tokenizer treats it as punctuation
//
// '|' must not reach the words table inside a word, because it is the MMS word
// delimiter token; createTokenizer rejects a text that still contains one.
func mapPipes(text string) string {
	if !strings.ContainsRune(text, '|') {
		return text
	}
	runes := []rune(text)
	var result = make([]rune, 0, len(runes))
	for i := 0; i < len(runes); {
		if runes[i] != '|' {
			result = append(result, runes[i])
			i++
			continue
		}
		end := i
		for end < len(runes) && runes[end] == '|' {
			end++
		}
		// The letter before is the base rune of whatever combining marks precede the run.
		var before, after rune
		for j := i - 1; j >= 0; j-- {
			if !isCombiningMark(runes[j]) {
				before = runes[j]
				break
			}
		}
		if end < len(runes) {
			after = runes[end]
		}
		run := end - i
		switch {
		case isScriptLetter(before, unicode.Cyrillic) || (!unicode.IsLetter(before) && isScriptLetter(after, unicode.Cyrillic)):
			for k := 0; k < run; k++ {
				result = append(result, 'Ӏ')
			}
		case (isScriptLetter(before, unicode.Latin) || (!unicode.IsLetter(before) && isScriptLetter(after, unicode.Latin))) && run <= 2:
			if run == 1 {
				result = append(result, 'ǀ')
			} else {
				result = append(result, 'ǁ')
			}
		default:
			result = append(result, runes[i:end]...)
		}
		i = end
	}
	return string(result)
}

func isScriptLetter(r rune, script *unicode.RangeTable) bool {
	return unicode.IsLetter(r) && unicode.Is(script, r)
}

// tokenizeScriptText splits text into a sequence of W/S/P/V tokens. It is a pure
// function of its input so it can be tested directly, without a database.
//
// The text is first stripped of invisible format characters (isIgnorable),
// normalized to NFC, and has letters typed as '|' replaced (mapPipes), so the
// words table holds exactly one spelling of each word.
// The MMS adapter's vocabulary and training labels are built from these words.
func tokenizeScriptText(ctx context.Context, text string) ([]wordToken, *log.Status) {
	text = mapPipes(norm.NFC.String(StripIgnorable(text)))
	const (
		begin = iota
		space
		word
		wordPunct
		verseNum
		inVerseNum
		verseSuffix
		endVerseNum
		nextVerseNum
	)
	var tokens = make([]wordToken, 0, 64)
	var term = make([]rune, 0, 32)
	var punct rune
	var verseDigits []rune
	var verseValue int
	var state = begin

	// setVerseValue converts the digits collected so far, in any script, to verseValue.
	setVerseValue := func() *log.Status {
		v, ok := parseDigits(string(verseDigits))
		if !ok {
			return log.ErrorNoErr(ctx, 500, "Invalid verse number", string(verseDigits), "in", text)
		}
		verseValue = v
		return nil
	}

	flushWord := func() {
		if len(term) > 0 {
			tokens = append(tokens, wordToken{ttype: `W`, text: term})
			term = make([]rune, 0, 32)
		}
	}
	flushSpace := func() {
		if len(term) > 0 {
			tokens = append(tokens, wordToken{ttype: `S`, text: term})
			term = make([]rune, 0, 32)
		}
	}
	flushVerse := func() {
		tokens = append(tokens, wordToken{ttype: `V`, text: term, verseNum: verseValue})
		term = make([]rune, 0, 32)
	}
	emitPunct := func(r rune) {
		tokens = append(tokens, wordToken{ttype: `P`, text: []rune{r}})
	}
	parseErr := func(expected string, actual rune) *log.Status {
		return log.ErrorNoErr(ctx, 500, "Expected", expected, "but found", string(actual), "in", text)
	}
	// beginToken classifies tok as if the tokenizer were starting fresh (state
	// begin) and returns the resulting state. It is shared by the begin state
	// and by the verseNum state's fallback when '{' turns out not to open a
	// verse marker.
	beginToken := func(tok rune) int {
		if IsSpace(tok) {
			term = append(term, tok)
			return space
		} else if unicode.IsLetter(tok) || unicode.IsNumber(tok) {
			term = append(term, tok)
			return word
		} else if tok == '{' {
			term = append(term, tok)
			return verseNum
		}
		emitPunct(tok)
		return begin
	}

	for _, tok := range text {
		if isCombiningMark(tok) {
			switch state {
			case word:
				term = append(term, tok)
			case wordPunct:
				term = append(term, punct, tok)
				punct = 0
				state = word
			case begin:
				term = append(term, tok)
				state = word
			case space:
				flushSpace()
				term = append(term, tok)
				state = word
			case verseNum:
				// Not a verse marker after all: '{' followed directly by a
				// combining mark can't be a digit, so it's the same
				// non-verse-marker case as beginToken's fallback.
				term = term[:0]
				emitPunct('{')
				term = append(term, tok)
				state = word
			case verseSuffix:
				// glue to the suffix letter, e.g. a combining mark on {31ख}
				term = append(term, tok)
			default: // inVerseNum, endVerseNum, nextVerseNum
				return nil, parseErr("a verse number digit, '{', '}', '-' or '_'", tok)
			}
			continue
		}
		switch state {
		case begin:
			state = beginToken(tok)
		case space:
			if IsSpace(tok) {
				term = append(term, tok)
			} else if unicode.IsLetter(tok) || unicode.IsNumber(tok) {
				flushSpace()
				term = append(term, tok)
				state = word
			} else if tok == '{' {
				flushSpace()
				term = append(term, tok)
				state = verseNum
			} else { // punctuation
				flushSpace()
				emitPunct(tok)
				state = begin
			}
		case word:
			if IsSpace(tok) {
				flushWord()
				term = append(term, tok)
				state = space
			} else if unicode.IsLetter(tok) || unicode.IsNumber(tok) {
				term = append(term, tok)
			} else if tok == '{' {
				flushWord()
				term = append(term, tok)
				state = verseNum
			} else { // possible mid-word punctuation, e.g. hyphen or apostrophe
				punct = tok
				state = wordPunct
			}
		case wordPunct:
			if IsSpace(tok) {
				flushWord()
				emitPunct(punct)
				punct = 0
				term = append(term, tok)
				state = space
			} else if unicode.IsLetter(tok) || unicode.IsNumber(tok) {
				term = append(term, punct, tok)
				punct = 0
				state = word
			} else if tok == '{' {
				flushWord()
				emitPunct(punct)
				punct = 0
				term = append(term, tok)
				state = verseNum
			} else { // a second punctuation mark: the first one does not join the word
				flushWord()
				emitPunct(punct)
				punct = 0
				emitPunct(tok)
				state = begin
			}
		case verseNum: // just consumed '{', a digit must come next
			if unicode.IsDigit(tok) {
				term = append(term, tok)
				verseDigits = []rune{tok}
				state = inVerseNum
			} else {
				// Not a verse marker after all - e.g. a proper name flagged for
				// the narrator as {Name}. Treat the '{' as ordinary punctuation
				// and reprocess tok as if starting fresh.
				term = term[:0]
				emitPunct('{')
				state = beginToken(tok)
			}
		case inVerseNum:
			if unicode.IsDigit(tok) {
				term = append(term, tok)
				verseDigits = append(verseDigits, tok)
			} else if tok == '}' {
				term = append(term, tok)
				if status := setVerseValue(); status != nil {
					return nil, status
				}
				verseDigits = nil
				state = endVerseNum
			} else if tok == '-' || tok == '_' {
				// a range within a single marker, e.g. {10-11}: start over on the
				// digits of the second number so verseValue ends up holding it
				term = append(term, tok)
				verseDigits = nil
			} else if unicode.IsLetter(tok) {
				// a split-verse suffix, e.g. {6a} or the Kangri script's {31ख}:
				// the letter doesn't change verseValue, just tags along in term
				if status := setVerseValue(); status != nil {
					return nil, status
				}
				term = append(term, tok)
				state = verseSuffix
			} else {
				return nil, parseErr("a digit, letter, '-', '_' or '}'", tok)
			}
		case verseSuffix:
			if tok == '}' {
				term = append(term, tok)
				state = endVerseNum
			} else if unicode.IsLetter(tok) {
				term = append(term, tok)
			} else {
				return nil, parseErr("a letter or '}'", tok)
			}
		case endVerseNum: // just closed '}', may be followed by a range separator
			if tok == '-' || tok == '_' {
				term = append(term, tok)
				state = nextVerseNum
			} else if IsSpace(tok) {
				flushVerse()
				term = append(term, tok)
				state = space
			} else if unicode.IsLetter(tok) || unicode.IsNumber(tok) {
				flushVerse()
				term = append(term, tok)
				state = word
			} else if tok == '{' {
				flushVerse()
				term = append(term, tok)
				state = verseNum
			} else { // punctuation
				flushVerse()
				emitPunct(tok)
				state = begin
			}
		case nextVerseNum: // just consumed the range separator, '{' must come next
			if tok == '{' {
				term = append(term, tok)
				state = inVerseNum
			} else {
				return nil, parseErr("'{' after range separator", tok)
			}
		default:
			return nil, log.ErrorNoErr(ctx, 500, "tokenizeScriptText: unknown state", state)
		}
	}
	switch state {
	case word:
		flushWord()
	case wordPunct:
		flushWord()
		emitPunct(punct)
	case space:
		flushSpace()
	case endVerseNum:
		flushVerse()
	case begin:
		// nothing pending
	default: // verseNum, inVerseNum, nextVerseNum: a verse marker was left unclosed
		return nil, log.ErrorNoErr(ctx, 500, "tokenizeScriptText: text ended inside an unterminated verse number", text)
	}
	return tokens, nil
}

// GenerateWordPunct sets each word's WordPunct: the word with the punctuation that touches it.
// Punctuation before a word joins the next word, and punctuation after it the word before.
func GenerateWordPunct(words []generic.Word) {
	var leading string
	curIdx := -1
	lastScript := -1 // match ScriptId's type
	for i := range words {
		r := &words[i] // pointer → writes land in the slice, not a copy
		if r.ScriptId != lastScript {
			leading = ""
			curIdx = -1 // also close the trailing window at a script boundary
			lastScript = r.ScriptId
		}
		switch r.TType {
		case "W":
			r.WordPunct = leading + r.Word
			leading = ""
			curIdx = i
		case "P":
			if curIdx >= 0 {
				words[curIdx].WordPunct += r.Word // trailing → preceding word
			} else {
				leading += r.Word // leading → next word
			}
		case "S":
			curIdx = -1 // whitespace closes the trailing-attachment window
		}
	}
}
