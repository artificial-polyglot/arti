package generic

// AlignLine is the characters of one verse, as the proofing report's silence check reads them.
type AlignLine struct {
	Chars []AlignChar
}

// AlignChar is one character of a verse with its word, times, score and the silence after it.
type AlignChar struct {
	LineId      int64
	LineRef     VerseRef // e.g. GEN 1:3-5a or GEN 1 or GEN 1:49-2:1
	WordId      int64    // WordSeq, Word could be added
	Word        string
	WordPunct   string
	CharSeq     int
	Char        rune
	BeginTS     float64
	EndTS       float64
	FAScore     float64
	IsASR       bool
	Duration    float64
	Silence     float64
	SilencePos  int
	ScoreError  int
	SilenceLong int
}
