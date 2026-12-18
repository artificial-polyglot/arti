package timestamp_rpt

import (
	"github.com/artificial-polyglot/arti/cmd/output/proofing_rpt"
	"github.com/artificial-polyglot/arti/db"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
)

// Process writes the timestamp files for the verses in database, and returns them. See the
// package comment for the files.
func Process(database db.DBAdapter, req request.Request) ([]db.Output, *log.Status) {
	var output []db.Output
	verses, status := proofing_rpt.SelectCharData(database)
	if status != nil {
		return output, status
	}
	output = timestampWriters(database.Ctx, verses)
	return output, nil
}
