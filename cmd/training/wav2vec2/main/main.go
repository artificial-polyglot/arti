// Command wav2vec2 runs training on its own, outside the controller, given a request as YAML
// text. It calls [github.com/artificial-polyglot/arti/cmd/training/wav2vec2.Process], which
// expects the audio files in the current folder and leaves the model in the local model folder:
// it does not download the audio or save the model to the Models bucket, as a full run does.
//
// Usage:
//
//	wav2vec2 "$(cat request.yaml)"
package main

import (
	"context"
	"os"

	"github.com/artificial-polyglot/arti/cmd/training/wav2vec2"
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
		return log.ErrorNoErr(context.Background(), 500, "usage: wav2vec2 <request.yaml>")
	}
	yamlContent := args[0]
	component := courier.NewComponent(yamlContent, "wav2vec2")
	database, request, status := component.StartComponent()
	if status != nil {
		return status
	}
	defer database.Close()
	output, status := wav2vec2.Process(database, request)
	component.FinishComponent(output, status)
	if status != nil {
		return status
	}
	return nil
}
