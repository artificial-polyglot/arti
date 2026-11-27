package validate

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/artificial-polyglot/arti/input/precheck"
	"github.com/artificial-polyglot/arti/read/core"
	"github.com/artificial-polyglot/arti/request"
)

type TextFile struct {
	Name    string
	Content []byte
}

// ValidateAllWASM is the single entry point the WASM build exposes to
// runner_page.js's Save Button saves a yaml version of the request
// A json copy of the request is passed to ValidateAllWasm which
// validates the request - all within one Go call, so the two validation
// steps share state as plain pointer passing instead of needing any
// cross-WASM-call mechanism.
func ValidateAllWASM(jsonBytes []byte, audioNames []string, textFiles []TextFile) []string {
	var req request.Request
	err := json.Unmarshal(jsonBytes, &req)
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

type RequestValidator struct {
	ctx    context.Context
	errors []string
}

func (r *RequestValidator) add(msg string) {
	r.errors = append(r.errors, msg)
}

func ValidateRequest(ctx context.Context, req *request.Request) []string {
	var r RequestValidator
	r.ctx = ctx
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
