// Command qa_align runs Arti's speech to text step on its own, outside the controller. It
// takes a request as YAML text, and the run's database must already hold the results of the
// steps before it.
//
// Usage:
//
//	qa_align "$(cat request.yaml)"
//
// See package [github.com/artificial-polyglot/arti/cmd/speech_to_text/qa_align] for what the
// step does.
package main

import (
	"context"
	"os"

	"github.com/artificial-polyglot/arti/cmd/speech_to_text/qa_align"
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
		return log.ErrorNoErr(context.Background(), 500, "usage: qa_align <request.yaml>")
	}
	yamlContent := args[0]
	component := courier.NewComponent(yamlContent, "qa_align")
	database, request, status := component.StartComponent()
	if status != nil {
		return status
	}
	defer database.Close()
	output, status := qa_align.Process(database, request)
	component.FinishComponent(output, status)
	if status != nil {
		return status
	}
	return nil
}
