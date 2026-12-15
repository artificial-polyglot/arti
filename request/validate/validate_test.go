package validate

import (
	"context"
	"strings"
	"testing"

	"github.com/artificial-polyglot/arti/request"
)

// validRequest is a new qa_align run that passes every check.  Each test changes one thing.
func validRequest() request.Request {
	var req request.Request
	req.IsNew = true
	req.DatasetName = "Test1"
	req.Username = "tester"
	req.BibleId = "engweb"
	req.AudioData.BibleBrain.MP3_64 = true
	req.TextData.BibleBrain.TextPlain = true
	req.Timestamps.MMSAlign = true
	req.SpeechToText.QAAlign = true
	req.Output.CompareReport = true
	return req
}

func validateRequest(req *request.Request) []string {
	return ValidateRequest(context.Background(), req)
}

func TestValidRequest(t *testing.T) {
	req := validRequest()
	if errs := validateRequest(&req); len(errs) > 0 {
		t.Fatal(strings.Join(errs, "\n"))
	}
}

func TestValidTraining(t *testing.T) {
	req := validRequest()
	req.Training2 = request.Training2{ModelBase: "facebook/mms-1b", SampleType: "phrase", FAPrunePct: 5.5,
		BatchMB: 4, NumEpochs: 32, LearningRate: 9e-5, WarmupPct: 5, GradNormMax: 0.4, MinAudioSec: 1, LoggingSteps: 50}
	req.Training.MMSAdapter = request.MMSAdapter{BatchMB: 4, NumEpochs: 16, LearningRate: 1e-3, WarmupPct: 12, GradNormMax: 0.4}
	if errs := validateRequest(&req); len(errs) > 0 {
		t.Fatal(strings.Join(errs, "\n"))
	}
	if req.Training2.NoTraining || req.Training.NoTraining {
		t.Error("NoTraining should be false when num_epochs is set")
	}
}

// TestValidChapterAlign: timestamps chapter_align with the trained model it aligns with.
func TestValidChapterAlign(t *testing.T) {
	req := validRequest()
	req.Timestamps.MMSAlign = false
	req.Timestamps.ChapterAlign = true
	req.Training2.ModelBase = "facebook/mms-1b"
	if errs := validateRequest(&req); len(errs) > 0 {
		t.Fatal(strings.Join(errs, "\n"))
	}
}

// TestValidateErrors makes one change to a valid request and expects one error containing want.
func TestValidateErrors(t *testing.T) {
	tests := []struct {
		name   string
		change func(*request.Request)
		want   string
	}{
		{"no dataset_name", func(r *request.Request) { r.DatasetName = "" }, "dataset_name is empty"},
		{"no bible_id or language_iso", func(r *request.Request) { r.BibleId = "" }, "bible_id: or language_iso: is empty"},
		{"no username", func(r *request.Request) { r.Username = "" }, "username: is empty"},
		{"unknown OT book", func(r *request.Request) { r.Testament.OTBooks = []string{"XYZ"} }, "OT Book Id XYZ is not known"},
		{"NT book in ot_books", func(r *request.Request) { r.Testament.OTBooks = []string{"MAT"} }, "OT Book Id MAT is not known"},
		{"unknown NT book", func(r *request.Request) { r.Testament.NTBooks = []string{"GEN"} }, "NT Book Id GEN is not known"},
		{"new with database", func(r *request.Request) { r.Database.File = "/tmp/x.db" }, "When request IsNew, database must be blank"},
		{"existing without database", func(r *request.Request) { r.IsNew = false }, "When request IsNew=false, database must be filled in"},
		{"two database sources", func(r *request.Request) {
			r.IsNew = false
			r.Database.File = "/tmp/x.db"
			r.Database.AWSS3 = "s3://bucket/x.db"
		}, "only one database source"},
		{"two audio sources", func(r *request.Request) { r.AudioData.File = "/audio/*.mp3" }, "Only 1 source field can be set on AudioData"},
		{"two text sources", func(r *request.Request) { r.TextData.AWSS3 = "s3://bucket/text" }, "Only 1 source field can be set on TextData"},
		{"two timestamp sources", func(r *request.Request) { r.Timestamps.MMSFAVerse = true }, "Only 1 source field can be set on Timestamps"},
		{"chapter_align and mms_align", func(r *request.Request) {
			r.Timestamps.ChapterAlign = true
			r.Training2.ModelBase = "facebook/mms-1b"
		}, "Only 1 source field can be set on Timestamps"},
		{"chapter_align without model_base", func(r *request.Request) {
			r.Timestamps.MMSAlign = false
			r.Timestamps.ChapterAlign = true
		}, "chapter_align requires training2 model_base"},
		{"two speech_to_text", func(r *request.Request) { r.SpeechToText.MMS = true }, "Only 1 source field can be set on SpeechToText"},
		{"qa_align_phrases without qa_align", func(r *request.Request) {
			r.SpeechToText.QAAlign = false
			r.SpeechToText.MMS = true
			r.SpeechToText.QAAlignPhrases = true
		}, "qa_align_phrases requires qa_align"},
		{"two decoders", func(r *request.Request) {
			r.STTDecoder.Greedy = true
			r.STTDecoder.Kenlm = true
		}, "STTDecoder"},
		{"double quotes both", func(r *request.Request) {
			r.Compare.CompareSettings.DoubleQuotes.Remove = true
			r.Compare.CompareSettings.DoubleQuotes.Normalize = true
		}, "Only 1 field can be set on DoubleQuotes"},
		{"apostrophe both", func(r *request.Request) {
			r.Compare.CompareSettings.Apostrophe.Remove = true
			r.Compare.CompareSettings.Apostrophe.Normalize = true
		}, "Only 1 field can be set on Apostrophe"},
		{"hyphen both", func(r *request.Request) {
			r.Compare.CompareSettings.Hyphen.Remove = true
			r.Compare.CompareSettings.Hyphen.Normalize = true
		}, "Only 1 field can be set on Hyphen"},
		{"two diacritical marks", func(r *request.Request) {
			r.Compare.CompareSettings.DiacriticalMarks.NormalizeNFC = true
			r.Compare.CompareSettings.DiacriticalMarks.NormalizeNFD = true
		}, "Only 1 field can be set on DiacriticalMarks"},
		{"training2 without model_base", func(r *request.Request) {
			r.Training2 = request.Training2{SampleType: "phrase", FAPrunePct: 5.5, BatchMB: 4, NumEpochs: 32,
				LearningRate: 9e-5, WarmupPct: 5, GradNormMax: 0.4, MinAudioSec: 1, LoggingSteps: 50}
		}, "model_base is required in Training2"},
		{"training2 without sample_type", func(r *request.Request) {
			r.Training2 = request.Training2{ModelBase: "facebook/mms-1b", FAPrunePct: 5.5, BatchMB: 4, NumEpochs: 32,
				LearningRate: 9e-5, WarmupPct: 5, GradNormMax: 0.4, MinAudioSec: 1, LoggingSteps: 50}
		}, "sample_type is required in Training2"},
		{"training2 warmup_pct over 100", func(r *request.Request) {
			r.Training2 = request.Training2{ModelBase: "facebook/mms-1b", SampleType: "verse", FAPrunePct: 5.5, BatchMB: 4,
				NumEpochs: 32, LearningRate: 9e-5, WarmupPct: 120, GradNormMax: 0.4, MinAudioSec: 1, LoggingSteps: 50}
		}, "warmup_pct in Training2 must be more than 0 and at most 100"},
		{"training2 negative warmup_pct", func(r *request.Request) {
			r.Training2 = request.Training2{ModelBase: "facebook/mms-1b", SampleType: "verse", FAPrunePct: 5.5, BatchMB: 4,
				NumEpochs: 32, LearningRate: 9e-5, WarmupPct: -5, GradNormMax: 0.4, MinAudioSec: 1, LoggingSteps: 50}
		}, "warmup_pct in Training2 must be more than 0 and at most 100"},
		{"mms_adapter without learning_rate", func(r *request.Request) {
			r.Training.MMSAdapter = request.MMSAdapter{BatchMB: 4, NumEpochs: 16, WarmupPct: 12, GradNormMax: 0.4}
		}, "learning_rate is required in Training"},
		// depend.go
		{"existing s3 database marked new", func(r *request.Request) { r.Database.AWSS3 = "s3://bucket/x.db" }, "When database.aws_s3 is set, is_new must be false"},
		{"timestamps without text", func(r *request.Request) {
			r.TextData.BibleBrain.TextPlain = false
			r.Output.CompareReport = false
		}, "Timestamps are requested, but there is no text"},
		{"speech_to_text without audio", func(r *request.Request) {
			r.AudioData.BibleBrain.MP3_64 = false
			r.Timestamps.MMSAlign = false
		}, "Speech to Text is requested, but there is no audio"},
		{"report without qa_align", func(r *request.Request) {
			r.SpeechToText.QAAlign = false
			r.SpeechToText.MMS = true
		}, "output compare_report requested, but speech_to_text is not qa_align"},
		{"report on new dataset without speech_to_text", func(r *request.Request) { r.SpeechToText.QAAlign = false },
			"no speech_to_text qa_align and no existing dataset"},
		{"compare html_report with qa_align", func(r *request.Request) { r.Compare.HTMLReport = true }, "compare html_report cannot be used with speech_to_text qa_align"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := validRequest()
			tc.change(&req)
			errs := validateRequest(&req)
			if len(errs) == 0 {
				t.Fatalf("expected an error containing %q, got none", tc.want)
			}
			if !containsError(errs, tc.want) {
				t.Errorf("expected an error containing %q, got:\n%s", tc.want, strings.Join(errs, "\n"))
			}
		})
	}
}

func TestMultipleErrors(t *testing.T) {
	req := validRequest()
	req.DatasetName = ""
	req.Username = ""
	req.SpeechToText.MMS = true
	errs := validateRequest(&req)
	for _, want := range []string{"dataset_name is empty", "username: is empty", "Only 1 source field can be set on SpeechToText"} {
		if !containsError(errs, want) {
			t.Errorf("expected an error containing %q, got:\n%s", want, strings.Join(errs, "\n"))
		}
	}
}

// TestDefaults checks the fields that validation fills in when the request leaves them empty.
func TestDefaults(t *testing.T) {
	var req request.Request
	req.IsNew = true
	req.DatasetName = "My Test Run"
	req.Username = "tester"
	req.BibleId = "engweb"
	req.Compare.BaseDataset = "Base Run"
	if errs := validateRequest(&req); len(errs) > 0 {
		t.Fatal(strings.Join(errs, "\n"))
	}
	flags := map[string]bool{
		"AudioData.NoAudio":           req.AudioData.NoAudio,
		"TextData.NoText":             req.TextData.NoText,
		"Timestamps.NoTimestamps":     req.Timestamps.NoTimestamps,
		"SpeechToText.NoSpeechToText": req.SpeechToText.NoSpeechToText,
		"STTDecoder.NoSTTDecoder":     req.STTDecoder.NoSTTDecoder,
		"Training2.NoTraining":        req.Training2.NoTraining,
		"Training.NoTraining":         req.Training.NoTraining,
		"Testament.OT":                req.Testament.OT,
		"Testament.NT":                req.Testament.NT,
		"Detail.Verses":               req.Detail.Verses,
		"Detail.Words":                req.Detail.Words,
	}
	for name, set := range flags {
		if !set {
			t.Errorf("%s should default to true", name)
		}
	}
	if req.DatasetName != "My_Test_Run" || req.Compare.BaseDataset != "Base_Run" {
		t.Errorf("spaces should become underscores, got %q and %q", req.DatasetName, req.Compare.BaseDataset)
	}
	if req.BibleId != "ENGWEB" || req.LanguageISO != "eng" {
		t.Errorf("expected bible_id ENGWEB and language_iso eng, got %q and %q", req.BibleId, req.LanguageISO)
	}
}

func TestLanguageISOLowerCase(t *testing.T) {
	req := validRequest()
	req.LanguageISO = "LBE"
	if errs := validateRequest(&req); len(errs) > 0 {
		t.Fatal(strings.Join(errs, "\n"))
	}
	if req.LanguageISO != "lbe" {
		t.Errorf("expected language_iso lbe, got %q", req.LanguageISO)
	}
}

func containsError(errs []string, want string) bool {
	for _, e := range errs {
		if strings.Contains(e, want) {
			return true
		}
	}
	return false
}

// TestUseModel: use_model may name another dataset only in a request that does not train.
func TestUseModel(t *testing.T) {
	req := validRequest()
	req.UseModel = "N2SKN BSP"
	if errs := validateRequest(&req); len(errs) > 0 {
		t.Fatal(strings.Join(errs, "\n"))
	}
	if req.UseModel != "N2SKN_BSP" || req.ModelDataset() != "N2SKN_BSP" {
		t.Errorf("use_model %q, ModelDataset %q; want N2SKN_BSP", req.UseModel, req.ModelDataset())
	}
	req = validRequest()
	if req.ModelDataset() != "Test1" {
		t.Errorf("ModelDataset without use_model is %q; want the dataset name", req.ModelDataset())
	}
	train := request.Training2{ModelBase: "facebook/mms-1b", SampleType: "phrase", FAPrunePct: 5.5,
		BatchMB: 4, NumEpochs: 32, LearningRate: 9e-5, WarmupPct: 5, GradNormMax: 0.4, MinAudioSec: 1, LoggingSteps: 50}
	req.Training2 = train
	req.UseModel = "Test1" // its own dataset: allowed while training
	if errs := validateRequest(&req); len(errs) > 0 {
		t.Fatal(strings.Join(errs, "\n"))
	}
	req = validRequest()
	req.Training2 = train
	req.UseModel = "N2SKNBSP"
	errs := validateRequest(&req)
	if len(errs) != 1 || !strings.Contains(errs[0], "use_model N2SKNBSP") {
		t.Errorf("training with another dataset's model: got %q", errs)
	}
}
