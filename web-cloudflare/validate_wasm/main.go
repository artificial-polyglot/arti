// Command validate_wasm is validate.wasm, the WebAssembly program that lets the runner page check
// a run before anything is uploaded, with the same Go code Arti runs on the server (see package
// validate). It finds the problems the server would find, so a user sees them at once rather than
// in a failure email later. Only the content of script spreadsheets is not checked: their names
// are, but reading them would make the file much larger.
//
// It adds two JavaScript functions to the page, which runner_client.js calls:
//
//   - ValidateAll(requestJSON, audioNames, textFiles) checks the request, the names of the audio
//     and text files, and the content of each USX or USFM text file. textFiles is a list of
//     {name, bytes}.
//   - ValidateRequest(requestJSON) checks a request file dropped on the page to run on data
//     already in the input bucket, without files.
//
// Each returns {errors: [...]}, and no errors when everything was understood.
//
// It is built with TinyGo, which makes a much smaller file than Go, as this folder's README
// describes, into web-cloudflare/runner/public/validate.wasm. That folder's wasm_exec.js must come
// from the same TinyGo version.
package main

import (
	"fmt"
	"path/filepath"
	"syscall/js"

	"github.com/artificial-polyglot/arti/request/validate"
)

// ValidateAll(requestJSON, audioNames, textFiles), called by web-cloudflare/runner/public/runner_client.js:
// ValidateAll(requestJSON: string, audioNames: string[], textFiles: {name: string, bytes: Uint8Array}[])
// returns {errors: string[]}; no errors means the request and the files were understood.
func validateAll(this js.Value, args []js.Value) (result any) {
	defer func() {
		if r := recover(); r != nil {
			result = errorsResult([]string{fmt.Sprint("validation failed: ", r)})
		}
	}()
	if len(args) != 3 || args[0].Type() != js.TypeString || !isArray(args[1]) || !isArray(args[2]) {
		return errorsResult([]string{"ValidateAll(requestJSON, audioNames, textFiles) was called with the wrong arguments"})
	}
	requestJSON := []byte(args[0].String())

	audioNames := make([]string, args[1].Length())
	for i := range audioNames {
		audioNames[i] = filepath.Base(args[1].Index(i).String())
	}

	textFiles := make([]validate.TextFile, args[2].Length())
	for i := range textFiles {
		f := args[2].Index(i)
		data := f.Get("bytes")
		content := make([]byte, data.Get("length").Int())
		js.CopyBytesToGo(content, data)
		textFiles[i] = validate.TextFile{Name: filepath.Base(f.Get("name").String()), Content: content}
	}

	return errorsResult(validate.ValidateAllWASM(requestJSON, audioNames, textFiles))
}

// ValidateRequest(requestJSON), for a request file dropped on the runner page to run on data
// already in arti-input: returns {errors: string[]} for the request alone, checking no files.
func validateRequest(this js.Value, args []js.Value) (result any) {
	defer func() {
		if r := recover(); r != nil {
			result = errorsResult([]string{fmt.Sprint("validation failed: ", r)})
		}
	}()
	if len(args) != 1 || args[0].Type() != js.TypeString {
		return errorsResult([]string{"ValidateRequest(requestJSON) was called with the wrong arguments"})
	}
	return errorsResult(validate.ValidateRequestWASM([]byte(args[0].String())))
}

func isArray(v js.Value) bool {
	return js.Global().Get("Array").Call("isArray", v).Bool()
}

func errorsResult(errs []string) js.Value {
	list := make([]any, len(errs))
	for i, e := range errs {
		list[i] = e
	}
	return js.ValueOf(map[string]any{"errors": list})
}

func main() {
	js.Global().Set("ValidateAll", js.FuncOf(validateAll))
	js.Global().Set("ValidateRequest", js.FuncOf(validateRequest))
	select {}
}
