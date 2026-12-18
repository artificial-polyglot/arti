package proofing_rpt

import (
	"github.com/artificial-polyglot/arti/db"
	"github.com/artificial-polyglot/arti/generic"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
)

// Process writes the proofing report for the verses in database, and returns the report and the
// list of audio files. See the package comment, which notes that the report is a work in progress.
func Process(database db.DBAdapter, req request.Request) ([]db.Output, *log.Status) {
	var output []db.Output
	calc := NewAlignSilence(database)
	faLines, audioURLs, status := calc.Process(req.LanguageISO)
	if status != nil {
		return output, status
	}

	writer := newHTMLWriter(database.Ctx, database.Project)
	filename, status := writer.WriteReport(faLines, audioURLs, req.LanguageISO, req.SpeechToText)
	if status != nil {
		return output, status
	}
	out := db.Output{Component: "proofing_rpt", Report: "proofing_report", FilePath: filename}
	output = append(output, out)

	jsonName, status1 := generic.OutputAudioFiles(database.Ctx, audioURLs)
	if status1 != nil {
		return output, status1
	}
	out = db.Output{Component: "proofing_rpt", Report: "proofing_report", FilePath: jsonName}
	output = append(output, out)
	status = database.InsertOutput(output)
	if status != nil {
		return output, status
	}
	return output, nil
}
