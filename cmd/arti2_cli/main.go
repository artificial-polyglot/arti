// Command arti2_cli runs one Arti job on your own computer, such as a Mac, instead of in the
// Docker image. It does the same work as the image's arti2 program (see the Docker folder), but
// takes the name of a request file rather than its text:
//
//	arti2_cli request.yaml
//
// The run is saved to the output bucket and the notify lists are told, as for any job (see
// package courier). The output files are also kept on this computer, in FCBH_DATASET_TMP, with a
// copy of the run's database as a .sqlite file; their paths are printed as "Success:" lines (see
// controller.CLIProcessEntry). If the run fails, its error is printed and the program exits with
// 1.
//
// The computer needs what the image provides: the FCBH_ settings, including the three buckets,
// which a job would otherwise bring, and GOPROJ; the Python environments; ffmpeg; and, for
// training and speech to text, a GPU (CUDA, or Apple MPS). Secrets are read from the environment
// or the computer's credential store (see package secret). Section 10 of README_SETUP.md, Running
// locally, lists the settings.
package main

import (
	"fmt"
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
	if len(args) < 1 {
		_, _ = fmt.Fprintln(os.Stdout, "Usage: dataset  request.yaml")
		os.Exit(1)
	}
	var content, err = os.ReadFile(args[0])
	if err != nil {
		_, _ = fmt.Fprintln(os.Stdout, "Error reading yaml request file.")
		os.Exit(1)
	}
	outputFile, status := controller.CLIProcessEntry(content)
	if status != nil {
		_, _ = fmt.Fprintln(os.Stderr, status.String())
		os.Exit(1)
	} else {
		for _, file := range outputFile.FilePaths {
			_, _ = fmt.Fprintln(os.Stdout, `Success:`, file)
		}
	}
	return nil
}
