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
