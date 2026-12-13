package validate

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/artificial-polyglot/arti/request"
	"github.com/artificial-polyglot/arti/request/decode"
)

// TestRequestYamlFile decodes the documented request template, validates it, and checks that
// encoding to YAML and decoding again gives the same request.
func TestRequestYamlFile(t *testing.T) {
	content, err := os.ReadFile(`request_test.yaml`)
	if err != nil {
		t.Fatal(err)
	}
	req, status := decode.Decode(context.Background(), content)
	if status != nil {
		t.Fatal(status)
	}
	if errs := validateRequest(&req); len(errs) > 0 {
		t.Fatal(strings.Join(errs, "\n"))
	}
	yaml1, status := decode.Encode(context.Background(), "yaml", req)
	if status != nil {
		t.Fatal(status)
	}
	again, status := decode.Decode(context.Background(), []byte(yaml1))
	if status != nil {
		t.Fatal(status)
	}
	yaml2, status := decode.Encode(context.Background(), "yaml", again)
	if status != nil {
		t.Fatal(status)
	}
	if yaml1 != yaml2 {
		t.Errorf("YAML changed on a round trip:\n%s\n---\n%s", yaml1, yaml2)
	}
}

// TestParser sets every field in YAML and checks that each one decodes.
func TestParser(t *testing.T) {
	var test1 = `is_new: Yes
dataset_name: Test1  # should be a unique name
username: GaryNGriswold
bible_id: ENGWEB
language_iso: eng
alt_language: en
notify_ok: [emille@fcbhmail.org]
notify_err: [jbarndt@fcbhmail.org]
output:
  csv: Yes
  json: Yes
  sqlite: Yes
  compare_report: Yes
  proofing_report: Yes
  timestamp_data: Yes
testament:
  ot:
  ot_books: [GEN,EXO,LEV,NUM,DEU]
  nt: Yes
  nt_books: []
database:
  aws_s3: s3://bucket/path/Test1.db
  file: /Users/who/Test1.db
audio_data:
  bible_brain:
    mp3_64: Yes
    mp3_16: Y
    opus: y
  file: file:///Users/who/where.mp3
  aws_s3: http://west1/path
  post: Yes
  no_audio: Yes
text_data:
  bible_brain:
    text_usx_edit: Yes
    text_plain_edit: Yes
    text_plain: Yes
  file: /Users/who/where.mp3
  aws_s3: http://west1/path
  post: Yes
  no_text: Yes
timestamps:
  bible_brain: yes
  mms_fa_verse: yes
  mms_align: yes
  no_timestamps: yes
training2:
  redo_training: yes
  model_base: facebook/mms-1b
  sample_type: phrase
  fa_prune_pct: 5.5
  batch_mb: 4
  num_epochs: 32
  learning_rate: 9e-05
  warmup_pct: 5
  grad_norm_max: 0.4
  min_audio_sec: 1.5
  use_bf16: yes
  logging_steps: 50
  no_training: yes
training:
  redo_training: yes
  mms_adapter:
    batch_mb: 4
    num_epochs: 16
    learning_rate: 1e-3
    warmup_pct: 12.0
    grad_norm_max: 0.4
  no_training: yes
speech_to_text:
  mms_asr: Yes
  adapter_asr: Yes
  qa_align: Yes
  no_speech_to_text: Yes
stt_decoder:
  greedy: yes
  simple: yes
  hotwords: yes
  kenlm: yes
  no_stt_decoder: yes
stt_filters:
  space_hyphen: yes
  fa_boundary: yes
  char_pairs: yes
  hallucinations: yes
  missing_words: yes
detail:
  lines: yes
  verses: yes
  words: yes
compare:
  html_report: yes
  base_dataset: UseProject1
  gordon_filter: 4
  compare_settings:
    lower_case: yes
    remove_prompt_chars: yes
    remove_punctuation: yes
    double_quotes:
      remove: yes
      normalize: yes
    apostrophe:
      remove: yes
      normalize: yes
    hyphen:
      remove: yes
      normalize: yes
    diacritical_marks:
      remove: yes
      normalize_nfc: yes
      normalize_nfd: yes
      normalize_nfkc: yes
      normalize_nfkd: yes`
	req, status := decode.Decode(context.Background(), []byte(test1))
	if status != nil {
		t.Fatal(status)
	}
	if _, status = decode.Encode(context.Background(), "yaml", req); status != nil {
		t.Fatal(status)
	}
	cs := req.Compare.CompareSettings
	var boolTests = map[string]bool{
		"is_new":                          req.IsNew,
		"output.csv":                      req.Output.CSV,
		"output.json":                     req.Output.JSON,
		"output.sqlite":                   req.Output.Sqlite,
		"output.compare_report":           req.Output.CompareReport,
		"output.proofing_report":          req.Output.ProofingReport,
		"output.timestamp_data":           req.Output.TimestampData,
		"testament.nt":                    req.Testament.NT,
		"audio_data.mp3_64":               req.AudioData.BibleBrain.MP3_64,
		"audio_data.mp3_16":               req.AudioData.BibleBrain.MP3_16,
		"audio_data.opus":                 req.AudioData.BibleBrain.OPUS,
		"audio_data.no_audio":             req.AudioData.NoAudio,
		"text_data.text_usx_edit":         req.TextData.BibleBrain.TextUSXEdit,
		"text_data.text_plain_edit":       req.TextData.BibleBrain.TextPlainEdit,
		"text_data.text_plain":            req.TextData.BibleBrain.TextPlain,
		"text_data.no_text":               req.TextData.NoText,
		"timestamps.bible_brain":          req.Timestamps.BibleBrain,
		"timestamps.mms_fa_verse":         req.Timestamps.MMSFAVerse,
		"timestamps.mms_align":            req.Timestamps.MMSAlign,
		"timestamps.no_timestamps":        req.Timestamps.NoTimestamps,
		"training2.redo_training":         req.Training2.RedoTraining,
		"training2.use_bf16":              req.Training2.UseBF16,
		"training2.no_training":           req.Training2.NoTraining,
		"training.redo_training":          req.Training.RedoTraining,
		"training.no_training":            req.Training.NoTraining,
		"speech_to_text.mms_asr":          req.SpeechToText.MMS,
		"speech_to_text.adapter_asr":      req.SpeechToText.MMSAdapter,
		"speech_to_text.qa_align":         req.SpeechToText.QAAlign,
		"speech_to_text.no_speech":        req.SpeechToText.NoSpeechToText,
		"stt_decoder.greedy":              req.STTDecoder.Greedy,
		"stt_decoder.simple":              req.STTDecoder.Simple,
		"stt_decoder.hotwords":            req.STTDecoder.Hotwords,
		"stt_decoder.kenlm":               req.STTDecoder.Kenlm,
		"stt_decoder.no_stt_decoder":      req.STTDecoder.NoSTTDecoder,
		"stt_filters.space_hyphen":        req.STTFilters.SpaceHyphen,
		"stt_filters.fa_boundary":         req.STTFilters.FABoundary,
		"stt_filters.char_pairs":          req.STTFilters.CharPairs,
		"stt_filters.hallucinations":      req.STTFilters.Hallucinations,
		"stt_filters.missing_words":       req.STTFilters.MissingWords,
		"detail.lines":                    req.Detail.Lines,
		"detail.verses":                   req.Detail.Verses,
		"detail.words":                    req.Detail.Words,
		"compare.html_report":             req.Compare.HTMLReport,
		"compare.lower_case":              cs.LowerCase,
		"compare.remove_prompt_chars":     cs.RemovePromptChars,
		"compare.remove_punctuation":      cs.RemovePunctuation,
		"compare.double_quotes.remove":    cs.DoubleQuotes.Remove,
		"compare.double_quotes.normalize": cs.DoubleQuotes.Normalize,
		"compare.apostrophe.remove":       cs.Apostrophe.Remove,
		"compare.apostrophe.normalize":    cs.Apostrophe.Normalize,
		"compare.hyphen.remove":           cs.Hyphen.Remove,
		"compare.hyphen.normalize":        cs.Hyphen.Normalize,
		"compare.diacritical.remove":      cs.DiacriticalMarks.Remove,
		"compare.diacritical.nfc":         cs.DiacriticalMarks.NormalizeNFC,
		"compare.diacritical.nfd":         cs.DiacriticalMarks.NormalizeNFD,
		"compare.diacritical.nfkc":        cs.DiacriticalMarks.NormalizeNFKC,
		"compare.diacritical.nfkd":        cs.DiacriticalMarks.NormalizeNFKD,
	}
	for name, item := range boolTests {
		if !item {
			t.Errorf("%s should be true, but is not", name)
		}
	}
	var strs = map[string]string{
		"dataset_name":         req.DatasetName,
		"bible_id":             req.BibleId,
		"username":             req.Username,
		"database.aws_s3":      req.Database.AWSS3,
		"database.file":        req.Database.File,
		"audio_data.file":      req.AudioData.File,
		"audio_data.aws_s3":    req.AudioData.AWSS3,
		"text_data.file":       req.TextData.File,
		"text_data.aws_s3":     req.TextData.AWSS3,
		"training2.model_base": req.Training2.ModelBase,
		"training2.sample":     req.Training2.SampleType,
		"compare.base_dataset": req.Compare.BaseDataset,
	}
	for name, item := range strs {
		if len(item) == 0 {
			t.Errorf("%s should have a value, but is empty", name)
		}
	}
	tr := req.Training2
	if tr.FAPrunePct != 5.5 || tr.BatchMB != 4 || tr.NumEpochs != 32 || tr.LearningRate != 9e-05 ||
		tr.WarmupPct != 5 || tr.GradNormMax != 0.4 || tr.MinAudioSec != 1.5 || tr.LoggingSteps != 50 {
		t.Errorf("training2 numbers did not decode: %+v", tr)
	}
	if req.Training.MMSAdapter.NumEpochs != 16 || req.Training.MMSAdapter.LearningRate != 1e-3 {
		t.Errorf("training mms_adapter numbers did not decode: %+v", req.Training.MMSAdapter)
	}
	if req.Compare.GordonFilter != 4 {
		t.Errorf("gordon_filter should be 4, not %d", req.Compare.GordonFilter)
	}
	if len(req.Testament.OTBooks) != 5 {
		t.Error(`OTBooks should have a length of 5, not`, len(req.Testament.OTBooks))
	}
	if len(req.Testament.NTBooks) != 0 {
		t.Error(`NTBooks should have a length of 0, not`, len(req.Testament.NTBooks))
	}
	if len(req.NotifyOk) != 1 {
		t.Error(`NotifyOk should have a length of 1, not`, len(req.NotifyOk))
	}
	if len(req.NotifyErr) != 1 {
		t.Error(`NotifyErr should have a length of 1, not`, len(req.NotifyErr))
	}
}

func TestParserRejectsUnknownField(t *testing.T) {
	_, status := decode.Decode(context.Background(), []byte("dataset_name: test\nwhisper: yes\n"))
	if status == nil {
		t.Error("expected an error for the unknown field whisper")
	}
}

func TestProcessAllowsBibleBrainTimestampsWithoutText(t *testing.T) {
	yaml := `dataset_name: test
bible_id: TESTBIBLE
username: tester
is_new: yes
timestamps:
  bible_brain: true
audio_data:
  bible_brain:
    mp3_64: yes
`
	req, status := decode.Decode(context.Background(), []byte(yaml))
	if status != nil {
		t.Fatalf("expected no error, got: %v", status)
	}
	if errs := validateRequest(&req); len(errs) > 0 {
		t.Fatalf("expected no error, got: %v", strings.Join(errs, "\n"))
	}
}

// TestValidateAllWASM passes JSON in, as runner_page.js does.
func TestValidateAllWASM(t *testing.T) {
	good, err := json.Marshal(validRequest())
	if err != nil {
		t.Fatal(err)
	}
	audio := []string{"N2_CCP_BBS_037_MRK_009_VOX.mp3"}
	text := []TextFile{{Name: "41MRKCCP.usfm", Content: []byte("\\id MRK\n\\c 9\n\\p\n\\v 1 Words of the verse.\n")}}
	if errs := ValidateAllWASM(good, audio, text); len(errs) > 0 {
		t.Errorf("expected no error, got:\n%s", strings.Join(errs, "\n"))
	}
	badText := []TextFile{{Name: "41MRKCCP.SFM", Content: []byte("\\id MRK\n\\c 9\n\\v 1 Bad \xff text\n")}}
	if errs := ValidateAllWASM(good, audio, badText); len(errs) != 1 || !strings.Contains(errs[0], "UTF-8") {
		t.Errorf("expected one UTF-8 error from reading the text, got:\n%s", strings.Join(errs, "\n"))
	}
	if errs := ValidateAllWASM(good, nil, nil); len(errs) != 1 {
		t.Errorf("expected one \"no upload files\" error, got:\n%s", strings.Join(errs, "\n"))
	}

	bad := validRequest()
	bad.Username = ""
	bad.SpeechToText.MMS = true
	badJSON, err := json.Marshal(bad)
	if err != nil {
		t.Fatal(err)
	}
	errs := ValidateAllWASM(badJSON, nil, nil)
	for _, want := range []string{"username: is empty", "Only 1 source field can be set on SpeechToText"} {
		if !containsError(errs, want) {
			t.Errorf("expected an error containing %q, got:\n%s", want, strings.Join(errs, "\n"))
		}
	}

	errs = ValidateAllWASM([]byte(`{"dataset_name": `), nil, nil)
	if len(errs) != 1 {
		t.Errorf("expected one JSON error, got %v", errs)
	}
}

// TestValidateRequestWASM checks a request with no files, as the runner page does for a dropped
// request file: the request's own errors are found, and missing files are not one of them.
func TestValidateRequestWASM(t *testing.T) {
	good, err := json.Marshal(validRequest())
	if err != nil {
		t.Fatal(err)
	}
	if errs := ValidateRequestWASM(good); len(errs) > 0 {
		t.Errorf("expected no error, got:\n%s", strings.Join(errs, "\n"))
	}
	bad := validRequest()
	bad.Username = ""
	badJSON, err := json.Marshal(bad)
	if err != nil {
		t.Fatal(err)
	}
	if errs := ValidateRequestWASM(badJSON); !containsError(errs, "username: is empty") {
		t.Errorf("expected an empty username error, got:\n%s", strings.Join(errs, "\n"))
	}
	if errs := ValidateRequestWASM([]byte(`{"dataset_name": "X", "whisper": true}`)); len(errs) != 1 || !strings.Contains(errs[0], "whisper") {
		t.Errorf("expected one unknown field error, got %v", errs)
	}
}

// TestValidateRequestResolvesBucketWords: the controller's validation replaces the bucket words
// with the job's buckets, keeps a real name only when it is the job's own, and refuses others.
func TestValidateRequestResolvesBucketWords(t *testing.T) {
	t.Setenv("FCBH_DATASET_IN_BUCKET", "cust-input")
	t.Setenv("FCBH_DATASET_IO_BUCKET", "cust-output")
	t.Setenv("FCBH_MODELS_BUCKET", "cust-models")
	read := func(audio, text string) (request.Request, []string) {
		yaml := `dataset_name: test
bible_id: TESTBIBLE
username: tester
is_new: yes
audio_data:
  aws_s3: ` + audio + `
text_data:
  aws_s3: ` + text + `
`
		req, status := decode.Decode(context.Background(), []byte(yaml))
		if status != nil {
			t.Fatalf("decode: %v", status)
		}
		return req, ValidateRequest(context.Background(), &req)
	}
	req, errs := read("s3://Input/F/audio/*.mp3", "s3://Input/F/text/*.usx")
	if len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	if req.AudioData.AWSS3 != "s3://cust-input/F/audio/*.mp3" || req.TextData.AWSS3 != "s3://cust-input/F/text/*.usx" {
		t.Errorf("resolved to %q and %q", req.AudioData.AWSS3, req.TextData.AWSS3)
	}
	for _, bucket := range []string{"other-input", "cust-input"} { // the job's own bucket is refused too
		_, errs = read("s3://Input/F/audio/*.mp3", "s3://"+bucket+"/F/text/*.usx")
		if !containsError(errs, "text_data.aws_s3: s3://"+bucket+"/F/text/*.usx: an s3:// path must start with") {
			t.Errorf("%s: errors: %v", bucket, errs)
		}
	}
}

func TestValidateRequestRunSection(t *testing.T) {
	read := func(platform string) (request.Request, []string) {
		yaml := `dataset_name: test
bible_id: TESTBIBLE
username: tester
is_new: yes
run:
  platform: ` + platform + `
  customer: dev
  submitted_by: someone@example.org
  submitted_at: "2026-12-12T20:15:00Z"
  image: garyngriswold/arti2:v0.1.166
  config_commit: abc1234
  timeout_minutes: 1000
  endpoint: gb0sb7j7fauouy
  gpu: BLACKWELL_96
`
		req, status := decode.Decode(context.Background(), []byte(yaml))
		if status != nil {
			t.Fatalf("decode: %v", status)
		}
		return req, ValidateRequest(context.Background(), &req)
	}
	req, errs := read("runpod")
	if containsError(errs, "run.") || req.Run.Endpoint != "gb0sb7j7fauouy" || req.Run.TimeoutMinutes != 1000 {
		t.Errorf("run %+v, errors %v", req.Run, errs)
	}
	if _, errs := read("lambda"); !containsError(errs, "run.platform must be one of runpod, runpod_pod, modal, not lambda") {
		t.Errorf("errors %v", errs)
	}
}
