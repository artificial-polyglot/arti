package qa_align

import (
	"github.com/artificial-polyglot/arti/db"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
)

// Process runs speech to text and forced alignment on every chapter of the request's audio,
// and writes the results into the *_qa_align tables of database. It returns no output files.
func Process(database db.DBAdapter, req request.Request) ([]db.Output, *log.Status) {
	var output []db.Output
	modelBase := req.Training2.ModelBase
	if modelBase == "" {
		modelBase = "mms_adapters"
	}
	asr := newQAAlign(database.Ctx, database, req.ModelDataset(), req.LanguageISO, req.AltLanguage, modelBase, req.Testament,
		req.SpeechToText.QAAlignPhrases)
	status := asr.ProcessFiles()
	if status != nil {
		return output, status
	}
	return output, nil
}
