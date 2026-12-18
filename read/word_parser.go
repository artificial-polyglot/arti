package read

import (
	"context"

	"github.com/artificial-polyglot/arti/db"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/read/core"
)

// WordParser reads the scripts table and writes the words table. The words are made by package
// core, which the web page also uses.
type WordParser struct {
	ctx  context.Context
	conn db.DBAdapter
	core core.WordParser
}

// NewWordParser returns a WordParser for the database conn.
func NewWordParser(conn db.DBAdapter) WordParser {
	var w WordParser
	w.ctx = conn.Ctx
	w.conn = conn
	w.core = core.NewWordParser(conn.Ctx)
	return w
}

// Parse splits every script into words, sets each word's text with its punctuation, and replaces
// the words table with them.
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
