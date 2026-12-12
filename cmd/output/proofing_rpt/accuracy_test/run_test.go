package accuracy

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/artificial-polyglot/arti/request"
	"github.com/artificial-polyglot/arti/tests"
	"gopkg.in/yaml.v3"
)

func TestDebugLocally(t *testing.T) {
	testCases := retrieveTestCases()
	tst := testCases[0]
	yamlString := CreateYaml(tst)
	tests.DirectSqlTest(yamlString, []tests.SqliteTest{}, t)
}

// TestWriteRequests writes a request file for each test case that is on, into
// $FCBH_DATASET_TMP/accuracy_test/, to submit from the run page.  Jobs are no longer submitted from
// the command line: the run page gives each job its customer's buckets (cmd/article/SPEC.md 3.8).
func TestWriteRequests(t *testing.T) {
	dir := filepath.Join(os.Getenv("FCBH_DATASET_TMP"), "accuracy_test")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tst := range retrieveTestCases() {
		if tst.On {
			path := filepath.Join(dir, tst.MediaId+".yaml")
			if err := os.WriteFile(path, []byte(CreateYaml(tst)), 0o644); err != nil {
				t.Fatal(err)
			}
			fmt.Println("wrote", path)
		}
	}
}

func CreateYaml(test testCase) string {
	var req request.Request
	req.IsNew = false
	req.DatasetName = test.MediaId
	req.Username = USERNAME
	req.LanguageISO = test.LanguageISO
	req.Priority = 3
	req.NotifyOk = []string{"ntfy/arti2"}
	req.NotifyErr = []string{"ntfy/arti2"}
	req.Testament = test.Testament
	req.Database.AWSS3 = "s3://Output/" + test.SetupDBOutput
	req.AudioData.AWSS3 = fmt.Sprintf("s3://Input/%s/%s", test.MediaName, test.AudioFilesKey)
	//	req.AudioProof.HTMLReport = true
	//req.Compare.HTMLReport = true
	//req.Compare.CompareSettings.LowerCase = true
	//req.Compare.CompareSettings.RemovePromptChars = true
	//req.Compare.CompareSettings.RemovePunctuation = true
	//req.Compare.CompareSettings.DoubleQuotes.Remove = true
	//req.Compare.CompareSettings.Apostrophe.Remove = true
	//req.Compare.CompareSettings.Hyphen.Remove = true
	//req.Compare.CompareSettings.DiacriticalMarks.NormalizeNFC = true
	bytes, err := yaml.Marshal(req)
	if err != nil {
		exit(err)
	}
	return string(bytes)
}
