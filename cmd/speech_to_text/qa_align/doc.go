// Package qa_align is Arti's speech to text step. It transcribes each verse of a recording with
// the model trained for the dataset and, in the same pass, aligns the verse's text to the audio.
// The Comparison step and the reports read its results.
//
// A request runs it with
//
//	speech_to_text:
//	  qa_align: true
//
// The controller calls [Process]. The program in the main folder runs the same step on its own;
// see Running it alone.
//
// # Input
//
// qa_align reads the run's database, which earlier steps filled. Forced alignment gave each verse
// its begin and end times in the chapter's audio. Those times cut the chapter's WAV file into one
// clip per verse, read directly from the file at exactly those times.
//
// With qa_align_phrases, each verse is instead cut into pieces at its phrases, the same phrases
// used in training. A model trained on phrases sometimes drops a phrase when it hears a whole
// verse at once. The pieces still cover all of the verse's audio. A pause of less than a second
// between two phrases is split between them. A longer pause becomes a piece of its own with no
// text, so anything spoken in it shows up as an addition. This needs the phrases table, which
// training makes with sample_type phrase.
//
// # The model
//
// The model is the one trained for the dataset, downloaded from the models bucket. training2's
// model_base names the base model it was trained from, facebook/mms-1b by default. A request's
// use_model can name another dataset's model, such as one trained on a closely related
// language. With model_base mms, the untrained facebook/mms-1b-all is used, for a language it
// already supports.
//
// The model runs in qa_align.py, a Python process that stays open for the whole run. Go sends
// it one chapter at a time, as JSON, and it runs the chapter's clips through the model in
// batches, sorted by length.
//
// # What is computed
//
// For each clip the model's output gives three things:
//
//   - Transcript: the most likely character in each 20 ms frame of audio (greedy decoding). No
//     language model or beam search is used, because they pull the transcript toward the
//     expected text and would hide real reading errors.
//   - Transcript times: the time of each transcribed character, so that the compare report can
//     highlight the text as the audio plays.
//   - Forced alignment: the text aligned to the same model output. This gives each character of
//     the text a time, and a score of how well the audio supports it. A low score points to a
//     likely error, even where the transcript matches.
//
// The results of a verse's pieces are joined into one result for the verse, as if it had been
// transcribed whole.
//
// # Output
//
// The results go into four tables of the run's database. Each is dropped and created again at
// the start of a run.
//
//   - scripts_qa_align: each verse's transcript, times and score
//   - words_qa_align: each word of the text, with its times and score
//   - chars_qa_align: each character of the text, with its times and score
//   - transcript_chars_qa_align: each character of the transcript, with its times
//
// All times are in seconds from the start of the chapter. A character's score is the model's
// probability for it, from 0 to 1, where 1 means that the audio fully supports it. A word's
// score is the geometric mean of its characters' scores, and a verse's score the geometric mean
// of its words' scores.
//
// # Testing on a Mac
//
// On Apple silicon, verses with a clip longer than 20 seconds are left out, so that the run can
// use the Mac's GPU. A run on a Mac is for testing only.
//
// # Running it alone
//
// The program in the main folder runs qa_align on a database whose audio is already aligned, for
// example to try another model on an earlier run. It takes the request as YAML text:
//
//	go run ./cmd/speech_to_text/qa_align/main "$(cat request.yaml)"
//
// Only a few parts of a request are needed:
//
//	is_new: false
//	dataset_name: N2ATGMLT
//	username: test_user
//	language_iso: atg
//	database:
//	  aws_s3: s3://Output/test_user/N2ATGMLT/arti/00001/database/N2ATGMLT.db
//	training2:
//	  model_base: facebook/mms-1b
//
// use_model, alt_language, testament and speech_to_text's qa_align_phrases are read too, when
// they are given. The audio is downloaded from where the database's audio_files table says it is.
//
// The program reads the database of an earlier run: database.aws_s3 names its path in the output
// bucket, or database.file a local copy, which is moved, not copied. Like a full run, the
// program then saves the request, the log, the database and the outputs as a new run in the
// output bucket, and sends the notify_ok or notify_err messages. Under go test it does neither,
// unless courier.IsCourierTest is set. It needs the same environment variables as a full run.
//
// # Environment
//
//   - FCBH_MODELS_BUCKET: the bucket that holds the models
//   - FCBH_MMS_ADAPTER_PYTHON: the Python that runs qa_align.py
//   - FCBH_DATASET_FILES: where the run's audio files were downloaded
//   - GOPROJ: the root of the repository, where qa_align.py is found
package qa_align
