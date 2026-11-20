package validation

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/artificial-polyglot/arti/request"
)

const trainingJSON = `{"published_epoch": 2, "epochs_run": 3, "stop_reason": "Reached the maximum of 3 epochs",
 "epochs": [
  {"epoch": 1, "loss": 2.5, "validation": {"fa_score": {"cer": 0.11, "num_samples": 9}, "silence": {"cer": 0.2, "num_samples": 2},
   "all": {"cer": 0.12, "num_samples": 10}, "verse": {"cer": 0.05, "num_samples": 500}}},
  {"epoch": 2, "loss": 0.5, "validation": {"fa_score": {"cer": 0.08, "num_samples": 9}, "silence": {"cer": null, "num_samples": 0},
   "all": {"cer": 0.09, "num_samples": 10}, "verse": {"cer": 0.01, "num_samples": 500},
   "verse_phrases": {"cer": 0.004, "num_samples": 500, "worst": [{"ref": "MAT 1:1", "edits": 3}]},
   "verse_gaps": {"cer": 0.005, "num_samples": 500}}},
  {"epoch": 3, "loss": 0.4, "validation": {"fa_score": {"cer": 0.07, "num_samples": 9}, "silence": {"cer": null, "num_samples": 0},
   "all": {"cer": 0.08, "num_samples": 10}, "verse": {"cer": 0.03, "num_samples": 500}}}]}`

func TestReadTrainingTable(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FCBH_DATASET_DB", dir)
	t.Setenv("FCBH_DATASET_TMP", dir)
	req := request.Request{LanguageISO: "lbe", DatasetName: "TEST"}
	if readTrainingTable(context.Background(), req) != nil {
		t.Fatal("expected no table without a model base")
	}
	req.Training2.ModelBase = "facebook/mms-1b"
	if readTrainingTable(context.Background(), req) != nil {
		t.Fatal("expected no table without training_info.json")
	}
	_, modelDir := request.ModelS3PrefixAndPath(req.Training2.ModelBase, req.LanguageISO)
	if err := os.MkdirAll(modelDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modelDir, "training_info.json"), []byte(trainingJSON), 0644); err != nil {
		t.Fatal(err)
	}
	table := readTrainingTable(context.Background(), req)
	if table == nil || len(table.Rows) != 3 || !table.HasVerse || table.VerseCount != 500 {
		t.Fatalf("unexpected table %+v", table)
	}
	if !table.Rows[1].Published || table.Rows[0].Published || table.Rows[1].Verse != "0.0100" || table.Rows[1].Silence != "" ||
		!table.HasPhrases || table.Rows[1].VersePhr != "0.0040" || table.Rows[0].VersePhr != "" ||
		!table.HasGaps || table.Rows[1].VerseGaps != "0.0050" {
		t.Errorf("unexpected row %+v", table.Rows[1])
	}
	path, status := generateReport(context.Background(), "TEST", "Phrases", cerResult{}, nil, nil, nil, table)
	if status != nil {
		t.Fatal(status)
	}
	html, _ := os.ReadFile(path)
	for _, want := range []string{"Training by Epoch", "2 published", "<th>Verse</th>", "<th>Verse by Phrase</th>", "<th>Verse with Gaps</th>", "500 trained verses", "Reached the maximum"} {
		if !strings.Contains(string(html), want) {
			t.Errorf("report is missing %q", want)
		}
	}
}

func TestTrainingTableWithoutVerse(t *testing.T) {
	info := trainingInfo{Epochs: []trainingEpoch{{Epoch: 1, Loss: 1, Validation: map[string]validationGroup{"all": {}}}}}
	table := buildTrainingTable(info)
	if table == nil || table.HasVerse || table.HasPhrases || table.HasGaps || table.Rows[0].All != "" {
		t.Errorf("unexpected table %+v", table)
	}
	if buildTrainingTable(trainingInfo{Epochs: []trainingEpoch{{Epoch: 1}}}) != nil {
		t.Error("expected no table when no epoch was validated")
	}
}
