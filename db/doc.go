// Package db holds the run's SQLite database, through which all of Arti's modules pass their
// results.
//
// Each run has its own database. Every module reads its input from it and writes its output to
// it, and a module depends only on the database, not on the other modules. At the end of a run the
// database is saved to the output bucket with the outputs (see package courier), so it is a
// complete record of how each result was reached. A later run can start from it (the request's
// database section), and leave out the steps whose results it already holds.
//
// # Opening a database
//
// [NewerDBAdapter] opens the run's database, FCBH_DATASET_DB/{username}/{dataset}.db, creating a
// new one when the request is new. [NewDBAdapter] opens a database by its path, or an in-memory
// one, and is used by tests and tools. Both return a [DBAdapter], which holds the connection and
// the queries on the core tables.
//
// # The core tables
//
// These tables are created with every database:
//
//   - ident: the dataset, its language and the Bible Brain ids of its text and audio
//   - scripts: one row per verse, or per script line for a script. It holds the text, the
//     verse's times and score from forced alignment, and its play times for the reports.
//   - words: the words of each verse, in order, each with its times and score. ttype tells a word
//     (W) from punctuation and other tokens.
//   - chars: the characters of each word, romanized, with their times and scores from mms_align
//   - audio_files: the audio files of the run, one per chapter or script line, and where they are
//   - request: the request of each run that used the database
//   - outputs: the files that the reports wrote
//
// script_mfcc and word_mfcc are used only by the older csv and json outputs.
//
// # Tables made by modules
//
// Other tables are created by the modules that fill them, with their own SQL, so that a module's
// queries stay beside its code:
//
//   - qa_align: scripts_qa_align, words_qa_align, chars_qa_align and transcript_chars_qa_align
//     (see package qa_align)
//   - training: pruned_data, pruned_silence and, for phrase samples, phrases (see package
//     wav2vec2)
//
// Times are in seconds from the start of the audio file, which normally holds a chapter, and
// scores are probabilities from 0 to 1.
package db
