package read

import (
	"context"

	"github.com/artificial-polyglot/arti/db"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/read/core"
)

// WordParser reads text scripts from the script table and produces the words table.  The words
// are made by read/core (see core/word_decode.go), which the WASM validator also uses.
type WordParser struct {
	ctx  context.Context
	conn db.DBAdapter
	core core.WordParser
}

func NewWordParser(conn db.DBAdapter) WordParser {
	var w WordParser
	w.ctx = conn.Ctx
	w.conn = conn
	w.core = core.NewWordParser(conn.Ctx)
	return w
}

func (w *WordParser) Parse() *log.Status {
	records, status := w.conn.SelectScripts()
	if status != nil {
		return status
	}
	status = w.core.ParseScripts(records)
	if status != nil {
		return status
	}
	words := w.core.TakeWords()
	core.GenerateWordPunct(words)
	w.conn.DeleteWords()
	status = w.conn.InsertWords(words)
	return status
}
