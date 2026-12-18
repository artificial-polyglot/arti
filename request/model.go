package request

import (
	"os"
	"path/filepath"
	"strings"
)

// Request is a whole request file. Each field is a top-level key of the YAML.
type Request struct {
	IsNew        bool         `yaml:"is_new" json:"is_new"`
	DatasetName  string       `yaml:"dataset_name" json:"dataset_name"`
	UseModel     string       `yaml:"use_model,omitempty" json:"use_model,omitempty"` // the dataset whose trained model inference uses; default dataset_name
	Username     string       `yaml:"username" json:"username"`
	BibleId      string       `yaml:"bible_id" json:"bible_id"`
	LanguageISO  string       `yaml:"language_iso" json:"language_iso"`
	AltLanguage  string       `yaml:"alt_language,omitempty" json:"alt_language,omitempty"`
	Priority     int          `yaml:"priority,omitempty" json:"priority,omitempty"`
	NotifyOk     []string     `yaml:"notify_ok" json:"notify_ok"`
	NotifyErr    []string     `yaml:"notify_err" json:"notify_err"`
	Output       Output       `yaml:"output,omitempty" json:"output,omitempty"`
	Testament    Testament    `yaml:"testament,omitempty" json:"testament,omitempty"`
	Database     Database     `yaml:"database,omitempty" json:"database,omitempty"`
	AudioData    AudioData    `yaml:"audio_data,omitempty" json:"audio_data,omitempty"`
	TextData     TextData     `yaml:"text_data,omitempty" json:"text_data,omitempty"`
	SheetColumns SheetColumns `yaml:"sheet_columns,omitempty" json:"sheet_columns,omitempty"` // experimental
	Timestamps   Timestamps   `yaml:"timestamps,omitempty" json:"timestamps,omitempty"`
	Training2    Training2    `yaml:"training2,omitempty" json:"training2,omitempty"`
	Training     Training     `yaml:"training,omitempty" json:"training,omitempty"`
	SpeechToText SpeechToText `yaml:"speech_to_text,omitempty" json:"speech_to_text,omitempty"`
	STTDecoder   STTDecoder   `yaml:"stt_decoder,omitempty" json:"stt_decoder,omitempty"`
	STTFilters   STTFilters   `yaml:"stt_filters,omitempty" json:"stt_filters,omitempty"`
	Detail       Detail       `yaml:"detail,omitempty" json:"detail,omitempty"`
	Compare      Compare      `yaml:"compare,omitempty" json:"compare,omitempty"`
	Run          Run          `yaml:"run,omitempty" json:"run,omitempty"` // written by the run Worker
}

// ModelDataset is the dataset whose trained model the run's inference uses: use_model, or else
// dataset_name.  A run that trains always uses its own dataset's model (the validator refuses a
// use_model naming another dataset when the request trains).
func (r Request) ModelDataset() string {
	if r.UseModel != `` {
		return r.UseModel
	}
	return r.DatasetName
}

// ModelS3PrefixAndPath returns where a model trained from modelBase is kept under the key
// langISO: its prefix in the Models bucket and its local folder. Despite the parameter's name, the
// key is a dataset name for models kept by dataset (see package model_store), and a language for
// the older models kept by language, such as the MMS adapters.
func ModelS3PrefixAndPath(modelBase string, langISO string) (string, string) {
	var prefix string
	if modelBase == "mms_adapter" {
		prefix = filepath.Join("mms_adapters", langISO)
	} else {
		prefix = filepath.Join(strings.ReplaceAll(modelBase, "/", "-"), langISO)
	}
	return prefix, filepath.Join(os.Getenv("FCBH_DATASET_DB"), prefix)
}

// GetTestUser is used for testing when there is no full request object.
func GetTestUser() string {
	return `GaryNTest`
}

// Output is the output section: which reports the run writes. csv, json and sqlite are older
// outputs, to be deleted.
type Output struct {
	CSV            bool `yaml:"csv,omitempty" json:"csv,omitempty"`       // to be deleted
	JSON           bool `yaml:"json,omitempty" json:"json,omitempty"`     // to be deleted
	Sqlite         bool `yaml:"sqlite,omitempty" json:"sqlite,omitempty"` // to be deleted
	CompareReport  bool `yaml:"compare_report,omitempty" json:"compare_report,omitempty"`
	ProofingReport bool `yaml:"proofing_report,omitempty" json:"proofing_report,omitempty"`
	TimestampData  bool `yaml:"timestamp_data,omitempty" json:"timestamp_data,omitempty"`
}

// Testament is the testament section: the whole Old or New Testament, or a list of their books.
// Call BuildBookMaps before Has, HasOT or HasNT.
type Testament struct {
	NT      bool     `yaml:"nt,omitempty" json:"nt,omitempty"`
	NTBooks []string `yaml:"nt_books,omitempty" json:"nt_books,omitempty"`
	OT      bool     `yaml:"ot,omitempty" json:"ot,omitempty"`
	OTBooks []string `yaml:"ot_books,omitempty" json:"ot_books,omitempty"`
	otMap   map[string]bool
	ntMap   map[string]bool
}

// BuildBookMaps prepares the book lists for Has, HasOT and HasNT.
func (t *Testament) BuildBookMaps() {
	t.otMap = make(map[string]bool)
	for _, book := range t.OTBooks {
		t.otMap[book] = true
	}
	t.ntMap = make(map[string]bool)
	for _, book := range t.NTBooks {
		t.ntMap[book] = true
	}
}

// Has reports whether the request includes bookId of the testament ttype, "NT" or "OT".
func (t *Testament) Has(ttype string, bookId string) bool {
	if ttype == `NT` {
		return t.HasNT(bookId)
	} else {
		return t.HasOT(bookId)
	}
}

// HasOT reports whether the request includes the Old Testament book bookId.
func (t *Testament) HasOT(bookId string) bool {
	if t.OT {
		return true
	}
	_, ok := t.otMap[bookId]
	return ok
}

// HasNT reports whether the request includes the New Testament book bookId.
func (t *Testament) HasNT(bookId string) bool {
	if t.NT {
		return true
	}
	_, ok := t.ntMap[bookId]
	return ok
}

// Database is the database section: the database of an earlier run to start from, as an s3://
// path or a local file.
type Database struct {
	AWSS3 string `yaml:"aws_s3,omitempty" json:"aws_s3,omitempty"`
	File  string `yaml:"file,omitempty" json:"file,omitempty"`
}

// AudioData is the audio_data section: where the audio is. One choice is given.
type AudioData struct {
	BibleBrain BibleBrainAudio `yaml:"bible_brain,omitempty" json:"bible_brain,omitempty"`
	File       string          `yaml:"file,omitempty" json:"file,omitempty"`
	AWSS3      string          `yaml:"aws_s3,omitempty" json:"aws_s3,omitempty"`
	POST       string          `yaml:"post,omitempty" json:"post,omitempty"`
	NoAudio    bool            `yaml:"no_audio,omitempty" json:"no_audio,omitempty"`
}

// AnyBibleBrain reports whether the audio comes from Bible Brain.
func (a AudioData) AnyBibleBrain() bool {
	return a.BibleBrain.MP3_64 || a.BibleBrain.MP3_16 || a.BibleBrain.OPUS
}

// BibleBrainAudio chooses which Bible Brain audio files to download.
type BibleBrainAudio struct {
	MP3_64      bool   `yaml:"mp3_64,omitempty" json:"mp3_64,omitempty"`
	MP3_16      bool   `yaml:"mp3_16,omitempty" json:"mp3_16,omitempty"`
	OPUS        bool   `yaml:"opus,omitempty" json:"opus,omitempty"`
	SetTypeCode string `yaml:"set_type_code,omitempty" json:"set_type_code,omitempty"`
}

// AudioType returns the Bible Brain audio type and codec of the choice, such as "MP3", "64kbps".
func (b BibleBrainAudio) AudioType() (string, string) {
	var result string
	var codec string
	if b.MP3_64 {
		result = `MP3`
		codec = `64kbps`
	} else if b.MP3_16 {
		result = `MP3`
		codec = `16kbps`
	} else if b.OPUS {
		result = `OPUS`
		codec = ``
	}
	return result, codec
}

// TextData is the text_data section: where the text is. One choice is given.
type TextData struct {
	BibleBrain BibleBrainText `yaml:"bible_brain,omitempty" json:"bible_brain,omitempty"`
	File       string         `yaml:"file,omitempty" json:"file,omitempty"`
	AWSS3      string         `yaml:"aws_s3,omitempty" json:"aws_s3,omitempty"`
	POST       string         `yaml:"post,omitempty" json:"post,omitempty"`
	NoText     bool           `yaml:"no_text,omitempty" json:"no_text,omitempty"`
}

// SheetColumns is the sheet_columns section, which is experimental: the column of each field in
// a script spreadsheet whose columns the script reader does not find by their headings.
type SheetColumns struct {
	BookCol      int `yaml:"book_col,omitempty" json:"book_col,omitempty"`
	ChapterCol   int `yaml:"chapter_col,omitempty" json:"chapter_col,omitempty"`
	VerseCol     int `yaml:"verse_col,omitempty" json:"verse_col,omitempty"`
	CharacterCol int `yaml:"character_col,omitempty" json:"character_col,omitempty"`
	ActorCol     int `yaml:"actor_col,omitempty" json:"actor_col,omitempty"`
	LineCol      int `yaml:"line_col,omitempty" json:"line_col,omitempty"`
	TextCol      int `yaml:"text_col,omitempty" json:"text_col,omitempty"`
}

// IsSet reports whether the book, chapter, verse, line and text columns are all given.
func (c SheetColumns) IsSet() bool {
	if c.BookCol == 0 {
		return false
	}
	if c.ChapterCol == 0 {
		return false
	}
	if c.VerseCol == 0 {
		return false
	}
	if c.LineCol == 0 {
		return false
	}
	if c.TextCol == 0 {
		return false
	}
	return true
}

// AnyBibleBrain reports whether the text comes from Bible Brain.
func (t TextData) AnyBibleBrain() bool {
	return t.BibleBrain.TextUSXEdit || t.BibleBrain.TextPlainEdit || t.BibleBrain.TextPlain
}

// BibleBrainText chooses which Bible Brain text to download.
type BibleBrainText struct {
	TextUSXEdit   bool `yaml:"text_usx_edit,omitempty" json:"text_usx_edit,omitempty"`
	TextPlainEdit bool `yaml:"text_plain_edit,omitempty" json:"text_plain_edit,omitempty"`
	TextPlain     bool `yaml:"text_plain,omitempty" json:"text_plain,omitempty"`
}

// MediaType is the kind of an input file: audio, or one of the text formats Arti reads.
type MediaType string

const (
	Audio         MediaType = "audio"
	AudioDrama    MediaType = "audio_drama"
	TextUSXEdit   MediaType = "text_usx_edit"
	TextUSFMEdit  MediaType = "text_usfm_edit"
	TextPlainEdit MediaType = "text_plain_edit"
	TextPlain     MediaType = "text_plain"
	TextScript    MediaType = "text_script"
	TextCSV       MediaType = "text_csv"
	// Deprecated: nothing in Arti uses this; it is kept for now and may be removed.
	TextSTT  MediaType = "text_stt"
	TextNone MediaType = ""
)

// TextType returns the MediaType of the Bible Brain text chosen, or TextNone.
func (b BibleBrainText) TextType() MediaType {
	var result MediaType
	if b.TextUSXEdit {
		result = TextUSXEdit
	} else if b.TextPlainEdit {
		result = TextPlainEdit
	} else if b.TextPlain {
		result = TextPlain
	} else {
		result = TextNone
	}
	return result
}

// IsFrom reports whether the media type matches ttype, a Bible Brain fileset type such as
// "text_usx".
func (t MediaType) IsFrom(ttype string) bool {
	var result = false
	switch t {
	case TextUSXEdit:
		result = ttype == `text_usx`
	case TextPlainEdit:
		result = ttype == `text_plain`
	case TextPlain:
		result = ttype == `text_plain`
	case TextScript:
		result = ttype == `text_script`
	case TextNone:
		result = ttype == `text_none`
	}
	return result
}

// Timestamps is the timestamps section: how verse times are found (see packages mms_align and
// chapter_align). mms_fa_verse is the obsolete MMS method, kept for comparison.
type Timestamps struct {
	BibleBrain   bool `yaml:"bible_brain,omitempty" json:"bible_brain,omitempty"`
	MMSFAVerse   bool `yaml:"mms_fa_verse,omitempty" json:"mms_fa_verse,omitempty"`
	MMSAlign     bool `yaml:"mms_align,omitempty" json:"mms_align,omitempty"`
	ChapterAlign bool `yaml:"chapter_align,omitempty" json:"chapter_align,omitempty"` // forced alignment of whole chapters with the trained model
	NoTimestamps bool `yaml:"no_timestamps,omitempty" json:"no_timestamps,omitempty"`
}

// Training2 is the training2 section: training a model for the dataset (see package wav2vec2).
type Training2 struct {
	RedoTraining bool    `yaml:"redo_training,omitempty" json:"redo_training,omitempty"`
	ModelBase    string  `yaml:"model_base,omitempty" json:"model_base,omitempty"`
	SampleType   string  `yaml:"sample_type,omitempty" json:"sample_type,omitempty"`
	FAPrunePct   float64 `yaml:"fa_prune_pct,omitempty" json:"fa_prune_pct,omitempty"`
	BatchMB      int     `yaml:"batch_mb,omitempty" json:"batch_mb,omitempty"`
	NumEpochs    int     `yaml:"num_epochs,omitempty" json:"num_epochs,omitempty"`
	LearningRate float64 `yaml:"learning_rate,omitempty" json:"learning_rate,omitempty"`
	WarmupPct    float64 `yaml:"warmup_pct,omitempty" json:"warmup_pct,omitempty"`
	GradNormMax  float64 `yaml:"grad_norm_max,omitempty" json:"grad_norm_max,omitempty"`
	MinAudioSec  float64 `yaml:"min_audio_sec,omitempty" json:"min_audio_sec,omitempty"`
	UseBF16      bool    `yaml:"use_bf16,omitempty" json:"use_bf16,omitempty"`
	LoggingSteps int     `yaml:"logging_steps,omitempty" json:"logging_steps,omitempty"`
	GradAccum    int     `yaml:"grad_accum,omitempty" json:"grad_accum,omitempty"` // batches per update; 0 or 1 is one
	NoTraining   bool    `yaml:"no_training,omitempty" json:"no_training,omitempty"`
}

// Training is the training section: the older MMS adapter training, whose code is in legacy.
type Training struct {
	RedoTraining bool       `yaml:"redo_training,omitempty" json:"redo_training,omitempty"`
	MMSAdapter   MMSAdapter `yaml:"mms_adapter,omitempty" json:"mms_adapter,omitempty"`
	NoTraining   bool       `yaml:"no_training,omitempty" json:"no_training,omitempty"`
}

// MMSAdapter is the settings of the older MMS adapter training.
type MMSAdapter struct {
	BatchMB      int     `yaml:"batch_mb,omitempty" json:"batch_mb,omitempty"`
	NumEpochs    int     `yaml:"num_epochs,omitempty" json:"num_epochs,omitempty"`
	LearningRate float64 `yaml:"learning_rate,omitempty" json:"learning_rate,omitempty"`
	WarmupPct    float64 `yaml:"warmup_pct,omitempty" json:"warmup_pct,omitempty"`
	GradNormMax  float64 `yaml:"grad_norm_max,omitempty" json:"grad_norm_max,omitempty"`
}

// SpeechToText is the speech_to_text section. qa_align is the current method (see package
// qa_align); mms_asr and adapter_asr are older methods, whose code is in legacy.
type SpeechToText struct {
	MMS            bool `yaml:"mms_asr,omitempty" json:"mms_asr,omitempty"`
	MMSAdapter     bool `yaml:"adapter_asr,omitempty" json:"adapter_asr,omitempty"`
	MMSASRAlign    bool `yaml:"mms_asr_align,omitempty" json:"mms_asr_align,omitempty"` // to be deleted
	QAAlign        bool `yaml:"qa_align,omitempty" json:"qa_align,omitempty"`
	QAAlignPhrases bool `yaml:"qa_align_phrases,omitempty" json:"qa_align_phrases,omitempty"` // qa_align cuts verses at their phrases
	NoSpeechToText bool `yaml:"no_speech_to_text,omitempty" json:"no_speech_to_text,omitempty"`
}

// STTDecoder is the stt_decoder section, which is experimental: the decoder used by the older
// speech to text methods. qa_align always decodes greedily.
type STTDecoder struct {
	Greedy       bool `yaml:"greedy,omitempty" json:"greedy,omitempty"`
	Simple       bool `yaml:"simple,omitempty" json:"simple,omitempty"`
	Hotwords     bool `yaml:"hotwords,omitempty" json:"hotwords,omitempty"`
	Kenlm        bool `yaml:"kenlm,omitempty" json:"kenlm,omitempty"`
	NoSTTDecoder bool `yaml:"no_stt_decoder,omitempty" json:"no_stt_decoder,omitempty"`
}

// String returns the decoder chosen, "greedy" by default.
func (d STTDecoder) String() string {
	if d.Greedy {
		return "greedy"
	} else if d.Simple {
		return "simple"
	} else if d.Hotwords {
		return "hotwords"
	} else if d.Kenlm {
		return "kenlm"
	} else {
		return "greedy"
	}
}

// STTFilters is the stt_filters section: which filters run before the reports (see package
// filters).
type STTFilters struct {
	SpaceHyphen    bool `yaml:"space_hyphen,omitempty" json:"space_hyphen,omitempty"`
	FABoundary     bool `yaml:"fa_boundary,omitempty" json:"fa_boundary,omitempty"`
	CharPairs      bool `yaml:"char_pairs,omitempty" json:"char_pairs,omitempty"`
	Hallucinations bool `yaml:"hallucinations,omitempty" json:"hallucinations,omitempty"`
	MissingWords   bool `yaml:"missing_words,omitempty" json:"missing_words,omitempty"`
}

// Detail is the detail section. verses reads a script by verse instead of by script line, words
// splits the text into words, and lines sets the detail of the older csv and json outputs.
type Detail struct {
	Lines  bool `yaml:"lines,omitempty" json:"lines,omitempty"`
	Verses bool `yaml:"verses,omitempty" json:"verses,omitempty"`
	Words  bool `yaml:"words,omitempty" json:"words,omitempty"`
}

//type AudioProof struct {
//	HTMLReport bool `yaml:"html_report,omitempty" json:"html_report,omitempty"`
//}

// Compare is the compare section, for the original compare report of two datasets, whose code
// is in legacy. The current compare report is output's compare_report.
type Compare struct {
	HTMLReport      bool            `yaml:"html_report,omitempty" json:"html_report,omitempty"`
	BaseDataset     string          `yaml:"base_dataset,omitempty" json:"base_dataset,omitempty"`
	GordonFilter    int             `yaml:"gordon_filter,omitempty" json:"gordon_filter,omitempty"`
	CompareSettings CompareSettings `yaml:"compare_settings,omitempty" json:"compare_settings,omitempty"`
}

// CompareSettings is how the original compare report prepares the two texts before comparing.
type CompareSettings struct {
	LowerCase         bool              `yaml:"lower_case,omitempty" json:"lower_case,omitempty"`
	RemovePromptChars bool              `yaml:"remove_prompt_chars,omitempty" json:"remove_prompt_chars,omitempty"`
	RemovePunctuation bool              `yaml:"remove_punctuation,omitempty" json:"remove_punctuation,omitempty"`
	DoubleQuotes      CompareChoice     `yaml:"double_quotes,omitempty" json:"double_quotes,omitempty"`
	Apostrophe        CompareChoice     `yaml:"apostrophe,omitempty" json:"apostrophe,omitempty"`
	Hyphen            CompareChoice     `yaml:"hyphen,omitempty" json:"hyphen,omitempty"`
	DiacriticalMarks  DiacriticalChoice `yaml:"diacritical_marks,omitempty" json:"diacritical_marks,omitempty"`
}

// CompareChoice removes or normalizes one kind of character in the original compare report.
type CompareChoice struct {
	Remove    bool `yaml:"remove,omitempty" json:"remove,omitempty"`
	Normalize bool `yaml:"normalize,omitempty" json:"normalize,omitempty"`
}

// DiacriticalChoice is how the original compare report treats diacritical marks.
type DiacriticalChoice struct {
	Remove        bool `yaml:"remove,omitempty" json:"remove,omitempty"`
	NormalizeNFC  bool `yaml:"normalize_nfc,omitempty" json:"normalize_nfc,omitempty"`
	NormalizeNFD  bool `yaml:"normalize_nfd,omitempty" json:"normalize_nfd,omitempty"`
	NormalizeNFKC bool `yaml:"normalize_nfkc,omitempty" json:"normalize_nfkc,omitempty"`
	NormalizeNFKD bool `yaml:"normalize_nfkd,omitempty" json:"normalize_nfkd,omitempty"`
}
