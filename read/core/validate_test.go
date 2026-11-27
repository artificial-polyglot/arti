package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/artificial-polyglot/arti/request"
)

// Local sample files; each test is skipped when its file is not on this machine.
var usxSample = filepath.Join(os.Getenv("HOME"), "FCBH2024/download/ATIWBT/ATIWBTN_ET-usx/057PHM.usx")
var usfmSample = filepath.Join(os.Getenv("HOME"), "FCBH2024/download/Text Files/SFM Text/41MATQAE.SFM")

func readSample(t *testing.T, path string) []byte {
	content, err := os.ReadFile(path)
	if err != nil {
		t.Skip("sample file not found:", path)
	}
	return content
}

func TestValidateTextFileWASM(t *testing.T) {
	var req request.Request
	req.Detail.Words = true
	usx := readSample(t, usxSample)
	if errs := ValidateTextFileWASM(req, "057PHM.usx", usx); len(errs) > 0 {
		t.Errorf("good USX: %v", errs)
	}
	// An unclosed element: the error must name the file and keep the XML error's line number
	bad := []byte(strings.Replace(string(usx), "</usx>", "", 1))
	errs := ValidateTextFileWASM(req, "057PHM.usx", bad)
	if len(errs) != 1 || !strings.Contains(errs[0], "057PHM.usx") || !strings.Contains(errs[0], "line") {
		t.Errorf("bad USX, want one error naming the file and line, got %v", errs)
	}
	errs = ValidateTextFileWASM(req, "41MATQAE.SFM", []byte("\\id MAT\n\\c 1\n\\v 1 Good \xff text\n"))
	if len(errs) != 1 || !strings.Contains(errs[0], "UTF-8") {
		t.Errorf("bad USFM, want one UTF-8 error, got %v", errs)
	}
	if errs = ValidateTextFileWASM(req, "notes.txt", []byte("anything")); len(errs) > 0 {
		t.Errorf("other files are not read, got %v", errs)
	}
}
