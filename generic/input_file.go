package generic

import (
	"path/filepath"

	"github.com/artificial-polyglot/arti/request"
)

// InputFile is one text or audio file of a request: where it is, and what its name says it holds.
// BaseURL is where it came from, s3:// or file://.
type InputFile struct {
	MediaId    string
	MediaType  request.MediaType
	Testament  string
	BookId     string // not used for text_plain
	BookSeq    string
	Chapter    int // only used for audio
	ChapterEnd int
	Verse      string // not sure how this is used but parseV4AudioFilename parses it.
	VerseEnd   string
	ScriptLine string
	Filename   string
	FileExt    string
	Directory  string
	BaseURL    string
}

// FilePath returns the file's local path.
func (i *InputFile) FilePath() string {
	return filepath.Join(i.Directory, i.Filename)
}
