// Package chapter_align finds verse times by forced alignment of each chapter's whole text to its
// audio with a trained model, instead of the base MMS model that mms_align uses.
//
// A request uses it with
//
//	timestamps:
//	  chapter_align: true
//	training2:
//	  model_base: facebook/mms-1b
//	use_model: N2ATGMLT
//
// The controller uses [ChapterAlign] in place of mms_align. It is meant for an oral Bible
// translation (OBT): audio in a language that has no written text. A closely related language
// often has a written Bible. A model is trained on that related language, and chapter_align uses
// it to align the related language's text with the OBT audio, to find where each verse is spoken.
// Because the OBT is a translation, not a reading of that text, the alignment can only be
// approximate.
//
// use_model names the dataset whose model is used, and without it the dataset's own model is
// used. training2's model_base names the base model it was trained from. The model must already
// exist: chapter_align does not train one. See cmd/speech_to_text/obt_align/SPEC.md for the plan
// this is part of.
//
// # How it works
//
// The model is downloaded from the Models bucket and run by chapter_align.py, a Python process
// that stays open for the run and loads the model as qa_align.py does. Each chapter's audio is
// converted to WAV and cut into windows of 20 seconds, each overlapping its neighbours by 2
// seconds on each side. Each window is run through the model, and only the middle of each is
// kept, so the windows join into one output for the whole chapter, with nothing lost or repeated.
// The text of all the chapter's verses is then aligned to that output in one pass. The windows are
// only for the alignment: chapter_align does no speech to text, which is left to qa_align.
//
// The text is normalized as it is for training, and aligned in its own script, not romanized as in
// mms_align. The text is not a transcript: it is the text given in the request, normally the
// language the model was trained on, so its characters are the ones the model knows. A character
// that the model never learned cannot be aligned, and is left out.
//
// # What is computed
//
// Each verse runs from its first aligned character to its last, and its score is the geometric
// mean of its characters' probabilities. A verse with no character in the model's vocabulary is
// given a zero-length time at the end of the verse before it. The verses are then padded, and
// given their play times, by the same rule as in mms_align (see [mms_align.PadVerses]). A chapter
// in which nothing aligns keeps its earlier verse times, and a warning is logged.
//
// # Output
//
// The verse times and scores are written to the scripts table of the run's database, as mms_align
// writes them, so qa_align and the reports use them unchanged. Only verse times are written, not
// word or character times, so chapter_align cannot prepare a dataset for training. It needs audio
// files by chapter, not by script line.
//
// # Environment
//
//   - FCBH_MODELS_BUCKET: the bucket that holds the models
//   - FCBH_MMS_ADAPTER_PYTHON: the Python that runs chapter_align.py
//   - FCBH_DATASET_TMP: where the WAV files are made, in a folder removed at the end
//   - GOPROJ: the root of the repository, where chapter_align.py is found
package chapter_align
