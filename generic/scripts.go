package generic

// Script and Word are the rows of the scripts and words tables.  They are defined here, not in db,
// so that read/core can decode text into them without importing db, whose sqlite driver cannot be
// built for the WASM validator (web-cloudflare/validate_wasm).  db.Script and db.word are aliases.

// Script is a row of the scripts table: a verse or a script line, its text and its times.
// ScriptTexts holds the pieces of text a reader collects before they are joined into ScriptText.
type Script struct {
	ScriptId      int
	DatasetId     int
	BookId        string
	ChapterNum    int
	ChapterEnd    int
	VerseStr      string
	VerseEnd      string
	VerseNum      int
	AudioFile     string
	ScriptNum     string
	UsfmStyle     string
	Person        string
	Actor         string
	ScriptText    string
	URoman        string
	ScriptTexts   []string
	ScriptBeginTS float64
	ScriptEndTS   float64
}

// Word is a row of the words table: one token of a script, in order. TType is W for a word, P for
// punctuation, S for space and V for a verse number.
type Word struct {
	VerseStr    string
	WordId      int
	ScriptId    int
	WordSeq     int
	VerseNum    int
	TType       string
	Word        string
	WordPunct   string
	WordBeginTS float64
	WordEndTS   float64
	FAScore     float64
	WordEncoded []float64 // Used by FASTTEXT
}
