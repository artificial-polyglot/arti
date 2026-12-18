package core

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/artificial-polyglot/arti/generic"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/utility/safe"
)

type stack []string

var hasStyle = map[string]bool{
	`book`: true, `para`: true, `char`: true, `cell`: true, `ms`: true, `note`: true, `sidebar`: true, `figure`: true}

//var numericPattern = regexp.MustCompile(`^\d+`)

// USXParser decodes USX text into scripts. read.USXParser reads the files and stores the scripts
// in the database; the web page calls USXDecodeBytes.
type USXParser struct {
	ctx context.Context
}

// NewUSXParser returns a USXParser.
func NewUSXParser(ctx context.Context) USXParser {
	var p USXParser
	p.ctx = ctx
	return p
}

// USXDecodeBytes is the entry point for the WASM validator (core/validate.go), which has the file's
// content but no file system or database.  It runs the same decode as read.USXParser.ProcessFiles,
// and returns the scripts as ProcessFiles would insert them, so they can be given to
// WordDecodeScripts.
func USXDecodeBytes(ctx context.Context, content []byte, filename string) ([]generic.Script, *log.Status) {
	p := NewUSXParser(ctx)
	records, titles, status := p.DecodeReader(ctx, bytes.NewReader(content), filename)
	if status != nil {
		return nil, status
	}
	records = p.AddChapterHeading(records, titles)
	records = p.CorrectScriptNum(records)
	return records, nil
}

// DecodeReader parses USX read from xmlFile; filename is used only in error messages.
func (p *USXParser) DecodeReader(ctx context.Context, xmlFile io.Reader, filename string) ([]generic.Script, TitleDesc, *log.Status) {
	var records []generic.Script
	var titles TitleDesc
	var status *log.Status
	var err error
	var stack stack
	var rec generic.Script
	var tagName string
	var chapterNum = 1
	var scriptNum = 0
	var verseNum int
	var verseStr = `0`
	var usfmStyle string
	// encoding/xml rejects invalid UTF-8 itself, but a leading byte order mark is not
	// skipped, so drop it here.
	reader := bufio.NewReader(xmlFile)
	if bom, _ := reader.Peek(3); bytes.Equal(bom, []byte("\xEF\xBB\xBF")) {
		_, _ = reader.Discard(3)
	}
	decoder := xml.NewDecoder(reader)
	for {
		var token xml.Token
		token, err = decoder.Token()
		if err == io.EOF {
			break // End of file
		}
		if err != nil {
			return records, titles, log.Error(ctx, 500, err, "Error parsing XML token in USX file:", filename)
		}
		switch se := token.(type) {
		//[StartElement], [EndElement], [CharData], [Comment], [ProcInst], [Directive].
		case xml.StartElement:
			tagName = se.Name.Local
			if tagName == `book` {
				rec.BookId = p.findAttr(se, `code`)
			} else if tagName == `chapter` {
				chapterNum = p.findIntAttr(se, `number`)
			} else if tagName == `verse` {
				verseStr = p.findAttr(se, `number`)
				verseNum = p.findIntAttr(se, `number`)
			}
			if hasStyle[tagName] {
				usfmStyle = tagName + `.` + p.findAttr(se, `style`)
				if include(usfmStyle) { // This if fileters out the non-script code
					stack = stack.Push(usfmStyle)
				} else {
					err = decoder.Skip()
					if err != nil {
						status = log.Error(ctx, 500, err, "Error skipping element in USX file:", filename)
						return records, titles, status
					}
				}
			}
		case xml.CharData:
			text := string(se)
			if len(strings.TrimSpace(text)) > 0 {
				// This is needed because scripts use {n} as a verse number.
				if strings.Contains(text, "{") || strings.Contains(text, "}") {
					text = strings.Replace(text, `{`, `(`, -1)
					text = strings.Replace(text, `}`, `)`, -1)
				}
				if usfmStyle == `para.h` {
					titles.heading = text
				} else if usfmStyle == `para.mt` || usfmStyle == `para.mt1` || usfmStyle == `para.mt2` || usfmStyle == `para.mt3` {
					titles.title = append(titles.title, text)
				} else {
					rec.ScriptTexts = append(rec.ScriptTexts, text)
				}
			}
		case xml.EndElement:
			if hasStyle[se.Name.Local] {
				stack, usfmStyle, err = stack.Pop()
				if err != nil {
					return records, titles, log.Error(p.ctx, 500, err, "Empty stack, Unable to parse:", filename)
				}
			}
		}
		if chapterNum != rec.ChapterNum || verseNum != rec.VerseNum {
			if rec.BookId != `` && len(rec.ScriptTexts) > 0 {
				records = append(records, rec)
			}
			scriptNum++
			if chapterNum != rec.ChapterNum {
				scriptNum = 1
			}
			rec = generic.Script{BookId: rec.BookId, ChapterNum: chapterNum, ScriptNum: strconv.Itoa(scriptNum),
				VerseNum: verseNum, VerseStr: verseStr, UsfmStyle: usfmStyle}
		}
	}
	if rec.BookId != `` && len(rec.ScriptTexts) > 0 {
		records = append(records, rec)
	}
	return records, titles, status
}

// TitleDesc is the book title and chapter heading found while decoding, used by AddChapterHeading.
type TitleDesc struct {
	heading string
	title   []string
}

// AddChapterHeading adds the book title before the first script, and a heading for each chapter:
// the book's short name and the chapter number.
func (p *USXParser) AddChapterHeading(records []generic.Script, titles TitleDesc) []generic.Script {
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

// CorrectScriptNum numbers the scripts 1, 2, 3 and so on within each chapter.
func (p *USXParser) CorrectScriptNum(records []generic.Script) []generic.Script {
	var results = make([]generic.Script, 0, len(records))
	var scriptNum = 0
	var lastChapter = 0
	for _, rec := range records {
		if rec.ChapterNum != lastChapter {
			lastChapter = rec.ChapterNum
			scriptNum = 0
		}
		scriptNum += 1
		rec.ScriptNum = strconv.Itoa(scriptNum)
		results = append(results, rec)
	}
	return results
}

func (p *USXParser) findAttr(se xml.StartElement, name string) string {
	for _, attr := range se.Attr {
		if attr.Name.Local == name {
			return attr.Value
		}
	}
	return ``
}

func (p *USXParser) findIntAttr(se xml.StartElement, name string) int {
	val := p.findAttr(se, name)
	if val == `` {
		return 0
	} else {
		return safe.SafeVerseNum(val)
	}
}

func (s stack) Push(v string) stack {
	return append(s, v)
}

func (s stack) Pop() (stack, string, error) {
	l := len(s)
	if l < 1 {
		return s, "", errors.New("you tried to pop an empty stack")
	}
	return s[:l-1], s[l-1], nil
}
