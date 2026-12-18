package generic

// Char is a row of the chars table: one romanized character of a word, with its times and score
// from mms_align.
type Char struct {
	CharId int64
	WordId int64
	Seq    int
	Uroman rune
	Start  float64
	End    float64
	Score  float64
}
