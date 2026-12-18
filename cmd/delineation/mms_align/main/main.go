// Command mms_align runs forced alignment on its own, outside the controller, given a request
// as YAML text. It calls [github.com/artificial-polyglot/arti/cmd/delineation/mms_align.Process],
// which does not download the audio as a full run does: the audio files must be in the current
// folder.
//
// Usage:
//
//	mms_align "$(cat request.yaml)"
package main

import (
	"context"
	"os"

	"github.com/artificial-polyglot/arti/cmd/delineation/mms_align"
	"github.com/artificial-polyglot/arti/courier"
	log "github.com/artificial-polyglot/arti/logger"
)

func main() {
	status := run(os.Args[1:])
	if status != nil {
		os.Exit(1)
	}
}

func run(args []string) *log.Status {
	if len(args) != 1 {
		return log.ErrorNoErr(context.Background(), 500, "usage: mms_align <request.yaml>")
	}
	yamlContent := args[0]
	component := courier.NewComponent(yamlContent, "mms_align")
	database, request, status := component.StartComponent()
	if status != nil {
		return status
	}
	defer database.Close()
	output, status := mms_align.Process(database, request)
	if status != nil {
		return status
	}
	for _, out := range output {
		log.Info(context.Background(), out.Component, out.Report, out.FilePath)
	}
	component.FinishComponent(output, status)
	return nil
}
