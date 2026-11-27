package read

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/artificial-polyglot/arti/read/core"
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

// The []byte entry points must give exactly the scripts that ProcessFiles inserts from the file.
func TestUSXDecodeBytesMatchesFile(t *testing.T) {
	content := readSample(t, usxSample)
	ctx := context.Background()
	p := USXParser{ctx: ctx, core: core.NewUSXParser(ctx)}
	want, titles, status := p.decode(ctx, usxSample)
	if status != nil {
		t.Fatal(status)
	}
	want = p.core.CorrectScriptNum(p.core.AddChapterHeading(want, titles))
	got, status := core.USXDecodeBytes(ctx, content, filepath.Base(usxSample))
	if status != nil {
		t.Fatal(status)
	}
	if len(got) == 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("USXDecodeBytes gave %d scripts, the file decode %d, or they differ", len(got), len(want))
	}
	if status = core.WordDecodeScripts(ctx, got); status != nil {
		t.Error(status)
	}
}

func TestUSFMDecodeBytesMatchesFile(t *testing.T) {
	content := readSample(t, usfmSample)
	ctx := context.Background()
	p := USFMParser{ctx: ctx, core: core.NewUSFMParser(ctx)}
	want, titles, status := p.decode(usfmSample, "MAT")
	if status != nil {
		t.Fatal(status)
	}
	want = p.core.AddChapterHeading(want, titles)
	got, status := core.USFMDecodeBytes(ctx, content, filepath.Base(usfmSample), "MAT")
	if status != nil {
		t.Fatal(status)
	}
	if len(got) == 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("USFMDecodeBytes gave %d scripts, the file decode %d, or they differ", len(got), len(want))
	}
	if status = core.WordDecodeScripts(ctx, got); status != nil {
		t.Error(status)
	}
}
