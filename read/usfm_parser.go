package read

import (
	"context"
	"os"
	"path/filepath"

	"github.com/artificial-polyglot/arti/db"
	"github.com/artificial-polyglot/arti/generic"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/read/core"
)

// USFMParser reads USFM files and stores their scripts in the database. The decoding is done by
// package core, which the web page also uses.
type USFMParser struct {
	ctx  context.Context
	conn db.DBAdapter
	core core.USFMParser
}

// NewUSFMParser returns a USFMParser that writes to conn.
func NewUSFMParser(conn db.DBAdapter) USFMParser {
	var p USFMParser
	p.ctx = conn.Ctx
	p.conn = conn
	p.core = core.NewUSFMParser(conn.Ctx)
	return p
}

// ProcessFiles decodes each file, adds its title and chapter headings, and inserts its scripts.
func (p *USFMParser) ProcessFiles(inputFiles []generic.InputFile) *log.Status {
	var status *log.Status
	for _, file := range inputFiles {
		filename := filepath.Join(file.Directory, file.Filename)
		var records []db.Script
		var titles core.TitleDesc
		records, titles, status = p.decode(filename, file.BookId)
		if status != nil {
			return status
		}
		records = p.core.AddChapterHeading(records, titles)
		status = p.conn.InsertScripts(records)
		if status != nil {
			return status
		}
	}
	return status
}

func (p *USFMParser) decode(filename string, bookId string) ([]db.Script, core.TitleDesc, *log.Status) {
	content, err := os.ReadFile(filename)
	if err != nil {
		return nil, core.TitleDesc{}, log.Error(p.ctx, 500, err, "Failed to read USFM file")
	}
	return p.core.DecodeContent(content, filename, bookId)
}
