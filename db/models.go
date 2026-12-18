package db

import (
	"github.com/artificial-polyglot/arti/generic"
	"github.com/artificial-polyglot/arti/request"
)

// Ident is the row of the ident table: the dataset, its language, and the Bible Brain ids of its
// text and audio.
type Ident struct {
	DatasetId      int64
	BibleId        string
	AudioOTId      string
	AudioNTId      string
	TextOTId       string
	TextNTId       string
	TextSource     request.MediaType
	LanguageISO    string
	ASRLanguageISO string
	VersionCode    string
	LanguageId     int
	RolvId         int
	Alphabet       string
	LanguageName   string
	VersionName    string
}

// Script is a row of the scripts table. It and word are defined in generic (see
// generic/scripts.go), so that read/core can use them without importing db.
type Script = generic.Script
type word = generic.Word

// Timestamp is the times of one verse or word, as read or written by the older timestamp queries.
type Timestamp struct {
	Id        int
	VerseStr  string
	AudioFile string
	Text      string
	BeginTS   float64
	EndTS     float64
}

// MFCC is the audio features of one verse or word, used only by older code.
type MFCC struct {
	Id   int
	Rows int
	Cols int
	MFCC [][]float32
}

// Audio is a verse or a word with its audio: its reference, text, times and score. Forced
// alignment writes it, and speech to text reads it to cut the audio.
type Audio struct {
	WordId          int64          `json:"word_id,omitempty"` // Used only for Word table
	ScriptId        int64          `json:"script_id"`
	BookId          string         `json:"book_id"`
	ChapterNum      int            `json:"chapter_num"`
	ChapterEnd      int            `json:"chapter_end"`
	VerseStr        string         `json:"verse_str"`
	VerseEnd        string         `json:"verse_end"`
	VerseSeq        int            `json:"verse_seq"`
	WordSeq         int            `json:"word_seq"` // Used by Words, not Verses
	BeginTS         float64        `json:"begin_ts"`
	EndTS           float64        `json:"end_ts"`
	FAScore         float64        `json:"fa_score"`
	Uroman          string         `json:"uroman"` // Is this useful?
	Text            string         `json:"text"`
	Chars           []generic.Char `json:"-"`
	AudioFile       string         `json:"audio_file"`
	ScriptBeginTS   float64        `json:"script_begin_ts"` // Contains script TS when it is a word record
	ScriptEndTS     float64        `json:"script_end_ts"`   // Contains script TS when it is a word record
	ScriptFAScore   float64        `json:"script_fa_score"` // Contains script score when it is a word record
	PlayBeginTS     float64        `json:"-"`               // Verse audio for listening, see scripts.play_begin_ts
	PlayEndTS       float64        `json:"-"`
	AudioChapterWav string         `json:"-"` // Transient
	AudioVerseWav   string         `json:"-"` // Transient
}

// Output is one file a module wrote: the module (Component), the kind of report, and its path.
// It is a row of the outputs table.
type Output struct {
	Component string
	Report    string
	FilePath  string
}
