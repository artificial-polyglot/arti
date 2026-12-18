// Command arti2 runs one Arti job: the program in Arti's Docker image, built from this folder's
// Dockerfile and installed as /app/arti2.
//
// It takes the request as its one argument, as YAML text, not a file name, and runs it with the
// controller (see package controller). It exits with 1 if the run failed. The results are saved
// to the output bucket and the notify lists are told, by package courier, whether it succeeded
// or not.
//
//	/app/arti2 "$(cat request.yaml)"
//
// # The image
//
// The image holds Arti, the Python environments and models it runs (see package stdio_exec),
// and ffmpeg. Its settings point Arti's working folders (FCBH_DATASET_DB, FCBH_DATASET_FILES,
// FCBH_DATASET_TMP) and its log file into the container. It holds no secrets and names no
// buckets: a job brings its three buckets, and the secrets come from the platform's
// environment.
//
// The image starts handler.py, not this program. handler.py takes a job from RunPod, as a
// serverless worker or as a pod made for one job, checks that it names its buckets, empties the
// data folder, runs arti2 with the request, and empties the data folder again, so that nothing
// of one job is left on a machine that may be given to another. A pod then removes itself. On
// Modal, cmd/dispatch/modal/arti_modal.py runs arti2 in the same way.
package main

import (
	"context"
	"os"

	"github.com/artificial-polyglot/arti/controller"
	log "github.com/artificial-polyglot/arti/logger"
)

func main() {
	status := run(os.Args[1:])
	if status != nil {
		os.Exit(1)
	}
}

func run(args []string) *log.Status {
	var ctx = context.WithValue(context.Background(), "runType", "runpod")
	if len(args) != 1 {
		return log.ErrorNoErr(ctx, 500, "usage: arti2 <request.yaml>")
	}
	yamlString := args[0]
	yamlBytes := []byte(yamlString)
	var control = controller.NewController(ctx, yamlBytes)
	_, status := control.ProcessV2()
	return status
}
