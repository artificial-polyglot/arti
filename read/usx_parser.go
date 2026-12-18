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

// USXParser reads USX files and stores their scripts in the database. The decoding is done by
// package core, which the web page also uses.
type USXParser struct {
	ctx  context.Context
	conn db.DBAdapter
	core core.USXParser
}

// NewUSXParser returns a USXParser that writes to conn.
func NewUSXParser(conn db.DBAdapter) USXParser {
	var p USXParser
	p.ctx = conn.Ctx
	p.conn = conn
	p.core = core.NewUSXParser(conn.Ctx)
	return p
}

// ProcessFiles decodes each file, adds its title and chapter headings, numbers its scripts within
// each chapter, and inserts them.
func (p *USXParser) ProcessFiles(inputFiles []generic.InputFile) *log.Status {
	var status *log.Status
	for _, file := range inputFiles {
		filename := filepath.Join(file.Directory, file.Filename)
		var records []db.Script
		var titles core.TitleDesc
		records, titles, status = p.decode(p.ctx, filename) // Also edits out non-script elements
		if status != nil {
			return status
		}
		records = p.core.AddChapterHeading(records, titles)
		records = p.core.CorrectScriptNum(records)
		status = p.conn.InsertScripts(records)
		if status != nil {
			return status
		}
	}
	return status
}

func (p *USXParser) decode(ctx context.Context, filename string) ([]db.Script, core.TitleDesc, *log.Status) {
	xmlFile, err := os.Open(filename)
	if err != nil {
		return nil, core.TitleDesc{}, log.Error(ctx, 500, err, "USXParser could not open USX file:", filename)
	}
	defer xmlFile.Close()
	return p.core.DecodeReader(ctx, xmlFile, filename)
}
