package core

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/artificial-polyglot/arti/generic"
	log "github.com/artificial-polyglot/arti/logger"
)

// USFMParser decodes USFM text into scripts. read.USFMParser reads the files and stores the
// scripts in the database; the web page calls USFMDecodeBytes.

type USFMParser struct {
	ctx context.Context
	// transient variables
	styleMap   map[string]USFMStyle
	titleDesc  TitleDesc
	stack      usfmStack
	bookId     string
	chapterNum int
	verseStr   string
	verseNum   int
	usfmStyle  string
	text       []string
	skipUntil  string
	scripts    []generic.Script
	//testOut    *os.File
}

// NewUSFMParser returns a USFMParser.
func NewUSFMParser(ctx context.Context) USFMParser {
	var p USFMParser
	p.ctx = ctx
	p.styleMap = p.BuildUSFMMap()
	//p.testOut, _ = os.Create("out.txt")
	return p
}

// USFMStyle is the kind of a USFM marker, and whether its text is kept as script.
type USFMStyle struct {
	StyleType string // "book", "chapter", "verse", "para", "char", "note", etc.
	Keep      bool
}

// BuildUSFMMap returns the USFMStyle of each marker, such as p or s1, from the list of styles
// that USX and USFM share.
func (p *USFMParser) BuildUSFMMap() map[string]USFMStyle {
	result := make(map[string]USFMStyle)
	for key, keep := range usfm {
		parts := strings.SplitN(key, ".", 2)
		if len(parts) != 2 {
			continue
		}
		styleType := parts[0]
		code := parts[1]
		result[code] = USFMStyle{
			StyleType: styleType,
			Keep:      keep,
		}
	}
	return result
}

// USFMDecodeBytes is the entry point for the WASM validator (core/validate.go), which has the file's
// content but no file system or database.  It runs the same decode as read.USFMParser.ProcessFiles,
// and returns the scripts as ProcessFiles would insert them, so they can be given to
// WordDecodeScripts.
func USFMDecodeBytes(ctx context.Context, content []byte, filename string, bookId string) ([]generic.Script, *log.Status) {
	p := NewUSFMParser(ctx)
	records, titles, status := p.DecodeContent(content, filename, bookId)
	if status != nil {
		return nil, status
	}
	records = p.AddChapterHeading(records, titles)
	return records, nil
}

// DecodeContent parses the content of a USFM file; filename is used only in error messages.
func (p *USFMParser) DecodeContent(content []byte, filename string, bookId string) ([]generic.Script, TitleDesc, *log.Status) {
	p.titleDesc = TitleDesc{}
	p.stack = usfmStack{}
	p.bookId = bookId
	p.chapterNum = 1
	p.verseStr = "0"
	p.verseNum = 0
	p.usfmStyle = ""
	p.text = nil
	p.skipUntil = ""
	p.scripts = nil
	var err error
	// Invalid UTF-8 would otherwise become U+FFFD when ranging over the string below
	// and end up as a "letter" in the words table and the MMS vocabulary.
	if !utf8.Valid(content) {
		return nil, p.titleDesc, log.ErrorNoErr(p.ctx, 500, "USFM file is not valid UTF-8:", filename)
	}
	content = bytes.TrimPrefix(content, []byte("\xEF\xBB\xBF")) // byte order mark
	const BEGIN = 1
	const SLASH = 2
	const STYLE = 3
	const STYLENUM = 4
	const ENDSTYLE = 5
	const TEXT = 6
	var style string
	var styleNum string
	var text []rune
	var state = BEGIN
	for _, ch := range string(content) {
		//fmt.Printf("state: %d, %s\n", state, char)
		//_, _ = fmt.Fprintln(p.testOut, "state:", state, "style:", style+styleNum, "text:", string(text), "ch:", string(ch), "[]text:", p.text)
		switch state {
		case BEGIN:
			if ch == '\\' {
				state = SLASH
			}
			// no error allows the file to start without a \ at the beginning
		case SLASH:
			if unicode.IsLetter(ch) {
				state = STYLE
				style = string(ch)
				styleNum = ""
			} else {
				return nil, p.titleDesc, log.ErrorNoErr(p.ctx, 500, "USFM parse error in", filename,
					"; backslash not followed by a style marker")
			}
		case STYLE:
			if unicode.IsLetter(ch) {
				state = STYLE
				style += string(ch)
			} else if unicode.IsDigit(ch) {
				state = STYLENUM
				styleNum = string(ch)
			} else if unicode.IsSpace(ch) {
				state = TEXT
				p.stack.Push(style, styleNum, false)
				text = []rune{}
			} else if ch == '*' {
				state = ENDSTYLE
				text = []rune{}
				p.stack.Push(style, styleNum, true)

			} else {
				return nil, p.titleDesc, log.ErrorNoErr(p.ctx, 500, "USFM parse error in", filename,
					"; unexpected character in style name")
			}
		case STYLENUM:
			if unicode.IsSpace(ch) {
				state = TEXT
				p.stack.Push(style, styleNum, false)
				text = []rune{}
			} else if ch == '*' {
				state = ENDSTYLE
				p.stack.Push(style, styleNum, true)
				text = []rune{}
			} else {
				return nil, p.titleDesc, log.ErrorNoErr(p.ctx, 500, "USFM parse error in", filename,
					"; unexpected character after style number")
			}
		case TEXT:
			if ch == '\\' {
				state = SLASH
				err = p.storeRecord(text)
				if err != nil {
					return nil, p.titleDesc, log.Error(p.ctx, 500, err, "USFM parse error 1 in", filename)
				}
				text = []rune{}
			} else { // state = TEXT
				text = append(text, ch)
			}
		case ENDSTYLE:
			if ch == '\\' {
				state = SLASH
				err = p.storeRecord([]rune{})
				if err != nil {
					return nil, p.titleDesc, log.Error(p.ctx, 500, err, "USFM parse error 2 in", filename)
				}
			} else {
				state = TEXT
				text = []rune{ch}
			}
		}
	}
	if len(text) > 0 {
		err = p.storeRecord(text)
		if err != nil {
			return nil, p.titleDesc, log.Error(p.ctx, 500, err, "USFM parse error 3 in", filename)
		}
	}
	p.flushPendingVerse()
	return p.scripts, p.titleDesc, nil
}

func (p *USFMParser) flushPendingVerse() {
	if p.verseStr != "" && p.verseStr != "0" {
		rec := generic.Script{
			DatasetId:   1,
			BookId:      p.bookId,
			ChapterNum:  p.chapterNum,
			VerseStr:    p.verseStr,
			VerseNum:    p.verseNum,
			UsfmStyle:   p.usfmStyle, //"v",
			ScriptTexts: p.text,
		}
		p.scripts = append(p.scripts, rec)
		p.text = nil
	}
}

func (p *USFMParser) storeRecord(text []rune) error {
	fullStyle, ok := p.stack.Pop()
	if !ok {
		if p.skipUntil == "" {
			if whole := strings.TrimSpace(string(text)); whole != "" {
				p.text = append(p.text, whole)
			}
		}
		return nil
	}
	style := fullStyle.Style
	styleNum := fullStyle.StyleNum
	//fmt.Printf("style: %s, styleNum: %s\n", style, styleNum)
	usfmStyle := p.styleMap[style]
	switch usfmStyle.StyleType {
	case "book":
		return nil
	case "chapter":
		p.flushPendingVerse()
		chapterNum, ok := parseDigits(strings.TrimSpace(string(text)))
		if !ok {
			return fmt.Errorf("invalid chapter number %q", string(text))
		}
		p.chapterNum = chapterNum
		p.verseStr = "0"
	case "verse":
		p.flushPendingVerse()
		// Split at the first Unicode space (regexp's \s is ASCII only, so it would
		// miss NBSP, U+2008, U+3000 and the like after the verse number).
		whole := strings.TrimSpace(string(text))
		verseText := ""
		if i := strings.IndexFunc(whole, unicode.IsSpace); i >= 0 {
			verseText = strings.TrimLeftFunc(whole[i:], unicode.IsSpace)
			whole = whole[:i]
		}
		p.verseStr = whole
		p.text = nil
		if verseText != "" {
			p.text = []string{verseText}
		}
		startVerse := strings.Split(p.verseStr, "-")
		verseNum, ok := parseDigits(startVerse[0])
		if !ok {
			return fmt.Errorf("invalid verse number %q", p.verseStr)
		}
		p.verseNum = verseNum
	default:
		if style == "h" {
			p.titleDesc.heading = strings.TrimSpace(string(text))
			return nil
		} else if style == "mt" {
			p.titleDesc.title = append(p.titleDesc.title, strings.TrimSpace(string(text)))
			return nil
		}
		if p.skipUntil == "" {
			if !usfmStyle.Keep {
				if usfmStyle.StyleType != "para" {
					p.skipUntil = style + styleNum + `*`
				}
			}
		} else { // p.skipUntil != ""
			if p.skipUntil == fullStyle.String() {
				p.skipUntil = ""
			}
		}
		whole := strings.TrimSpace(string(text))
		if usfmStyle.StyleType == "para" {
			p.usfmStyle = usfmStyle.StyleType + "." + style + styleNum
			if usfmStyle.Keep && len(whole) > 0 {
				p.text = append(p.text, whole)
			}
		} else {
			if p.skipUntil == "" && len(whole) > 0 {
				p.text = append(p.text, whole)
			}
		}
	}
	return nil
}

// AddChapterHeading adds the book title before the first script, and a heading for each chapter:
// the book's short name and the chapter number.
func (p *USFMParser) AddChapterHeading(records []generic.Script, titles TitleDesc) []generic.Script {
	var results = make([]generic.Script, 0, len(records)+300)
	if len(records) == 0 {
		return results
	}
	var rec = records[0]
	rec.VerseStr = `0`
	rec.VerseNum = 0
	rec.UsfmStyle = `para.mt`
	rec.ScriptTexts = []string{strings.Join(titles.title, " ")}
	results = append(results, rec)
	var lastChapter = 1
	for _, rec = range records {
		if lastChapter != rec.ChapterNum {
			lastChapter = rec.ChapterNum
			var rec2 = rec
			rec2.VerseStr = `0`
			rec2.VerseNum = 0
			rec2.UsfmStyle = `para.h`
			rec2.ScriptTexts = []string{titles.heading + " " + strconv.Itoa(rec.ChapterNum)}
			results = append(results, rec2)
		}
		results = append(results, rec)
	}
	return results
}
