package validate

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"runtime"
	"strings"

	"github.com/artificial-polyglot/arti/input/precheck"
	"github.com/artificial-polyglot/arti/read/core"
	"github.com/artificial-polyglot/arti/request"
)

// TextFile is a text file dropped on the web page: its name and its content.
type TextFile struct {
	Name    string
	Content []byte
}

// ValidateAllWASM is the single entry point the WASM build exposes to the runner web page
// (web-cloudflare/runner).  The page builds the request from a template and the dropped folder,
// and passes a JSON copy of it here with the names of the audio files and the text files' content:
// the request, the filenames and the text are validated in one Go call.  Unknown fields are errors,
// as they are when arti decodes the YAML (decode.Decode uses KnownFields), so a misspelled field in
// a template is caught before the run.
func ValidateAllWASM(jsonBytes []byte, audioNames []string, textFiles []TextFile) []string {
	var req request.Request
	decoder := json.NewDecoder(bytes.NewReader(jsonBytes))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&req)
	if err != nil {
		return []string{err.Error()}
	}
	errors := ValidateRequest(context.Background(), &req)
	filenames := make([]string, 0, len(audioNames)+len(textFiles))
	filenames = append(filenames, audioNames...)
	for _, txt := range textFiles {
		filenames = append(filenames, txt.Name)
	}
	errors2 := precheck.ValidateFilesWASM(req, filenames, true)
	errors = append(errors, errors2...)
	for _, file := range textFiles {
		errors3 := core.ValidateTextFileWASM(req, file.Name, file.Content)
		errors = append(errors, errors3...)
	}
	return errors
}

// ValidateRequestWASM checks a request on its own, for a run on data already in arti-input: the
// runner page passes a request file the user dropped, whose audio and text were checked when they
// were uploaded.  It decodes and validates the request exactly as ValidateAllWASM does, but checks
// no files.
func ValidateRequestWASM(jsonBytes []byte) []string {
	var req request.Request
	decoder := json.NewDecoder(bytes.NewReader(jsonBytes))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&req)
	if err != nil {
		return []string{err.Error()}
	}
	return ValidateRequest(context.Background(), &req)
}

type requestValidator struct {
	ctx    context.Context
	errors []string
}

func (r *requestValidator) add(msg string) {
	r.errors = append(r.errors, msg)
}

// ValidateRequest checks req, replaces its bucket words, and fills in its defaults. It returns a
// message for each problem, or nil when there is none. When req is valid, it also upper-cases
// bible_id and lower-cases language_iso, which it takes from bible_id when it is not given.
func ValidateRequest(ctx context.Context, req *request.Request) []string {
	var r requestValidator
	r.ctx = ctx
	// The bucket words (s3://Input/ etc.) become the job's buckets here, before validation and
	// before any download.  validate.wasm has no job, so it only checks them.
	r.errors = request.ResolveBuckets(req, os.Getenv, runtime.GOOS == "js")
	r.Validate(req)
	r.Depend(*req)
	if len(r.errors) > 0 {
		return r.errors
	}
	req.BibleId = strings.ToUpper(req.BibleId)
	req.LanguageISO = strings.ToLower(req.LanguageISO)
	if len(req.LanguageISO) == 0 && len(req.BibleId) > 3 {
		req.LanguageISO = strings.ToLower(req.BibleId[:3])
	}
	return nil
}
