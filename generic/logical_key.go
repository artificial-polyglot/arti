package generic

import (
	"strconv"
	"strings"
)

// LogicalKey is an experimental idea: a key that a module not written for the Bible could use for
// a Bible reference, and be certain it has a consistent meaning. VerseRef is the only key in use.
type LogicalKey interface {
	IsLogicalKey()
	UniqueKey() string
	Description() string
}

// VerseRef is a Bible reference: a book, chapter and verse, and for a range the chapter and verse
// it ends at. VerseStr may have a letter, such as 5a.
type VerseRef struct {
	BookId     string `json:"book_id"`
	ChapterNum int    `json:"chapter_num"`
	VerseStr   string `json:"verse_str"`
	ChapterEnd int    `json:"chapter_end"`
	VerseEnd   string `json:"verse_end"`
}

// IsLogicalKey marks VerseRef as a LogicalKey.
func (r VerseRef) IsLogicalKey() {}

// UniqueKey returns the reference by its start: "MAT", "MAT 5" or "MAT 5:3".
func (r VerseRef) UniqueKey() string {
	var result string
	if r.ChapterNum == 0 {
		result = r.BookId
	} else if r.VerseStr == `` {
		result = r.BookId + ` ` + strconv.Itoa(r.ChapterNum)
	} else {
		result = r.BookId + ` ` + strconv.Itoa(r.ChapterNum) + `:` + r.VerseStr
	}
	return result
}

// Description returns the whole reference, such as "MAT 5:3-6" or "MAT 5:3-6:2".
func (r VerseRef) Description() string {
	var result string
	if r.ChapterNum == 0 {
		result = r.BookId
	} else if r.VerseStr == `` {
		result = r.BookId + ` ` + strconv.Itoa(r.ChapterNum)
	} else if (r.ChapterEnd == 0 || r.ChapterEnd == r.ChapterNum) &&
		(r.VerseEnd == `` || r.VerseEnd == r.VerseStr) {
		result = r.BookId + ` ` + strconv.Itoa(r.ChapterNum) + `:` + r.VerseStr
	} else if r.ChapterEnd == 0 || r.ChapterEnd == r.ChapterNum {
		result = r.BookId + ` ` + strconv.Itoa(r.ChapterNum) + `:` + r.VerseStr + `-` + r.VerseEnd
	} else {
		result = r.BookId + ` ` + strconv.Itoa(r.ChapterNum) + `:` + r.VerseStr + `-` + strconv.Itoa(r.ChapterEnd) + `:` + r.VerseEnd
	}
	return result
}

// NewVerseRef parses a reference written as Description writes it.
func NewVerseRef(key string) VerseRef {
	var r VerseRef
	parts := strings.Split(key, ` `)
	r.BookId = parts[0]
	if len(parts) > 1 {
		parts = strings.Split(parts[1], `-`)
		pieces := strings.Split(parts[0], `:`)
		r.ChapterNum, _ = strconv.Atoi(pieces[0])
		if len(pieces) > 1 {
			r.VerseStr = pieces[1]
		}
		if len(parts) > 1 {
			pieces = strings.Split(parts[1], `:`)
			if len(pieces) == 1 {
				r.VerseEnd = pieces[0]
			} else {
				r.ChapterEnd, _ = strconv.Atoi(pieces[0])
				r.VerseEnd = pieces[1]
			}
		}
	}
	return r
}

////////////////// Example of other Use of Logical Key ///////////////

type publish struct {
	BookId     string
	ChapterNum int
	Page       int
	Paragraph  int
	Sentence   int
	sequence   int
}

func (p publish) IsLogicalKey()       {}
func (p publish) UniqueKey() string   { return "" }
func (p publish) Description() string { return "" }

// Deprecated: nothing in Arti uses this; it is kept for now and may be removed.
func NewPublish(key string) publish { return publish{} }
