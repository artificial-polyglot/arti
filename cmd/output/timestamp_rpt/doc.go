// Package timestamp_rpt writes the timestamp data: the time of every verse, word and character of
// the text in its chapter's audio, as JSON and CSV files for use outside Arti.
//
// A request writes it with
//
//	output:
//	  timestamp_data: true
//
// The controller calls [Process]. The program in the main folder writes the files on its own;
// see Running it alone.
//
// # Input
//
// The times come from qa_align's forced alignment of the text with the dataset's trained model
// (see package qa_align), read with proofing_rpt's SelectCharData. So the request must also run
// qa_align, in this run or an earlier one whose database is used. All times are in seconds from
// the start of the chapter's audio file. A verse's times are those of its first and last
// characters.
//
// # Output
//
// Process writes four files to FCBH_DATASET_TMP and returns them:
//
//   - all_timestamps.json: every verse, with its words, and each word with its characters, each
//     with its times and forced alignment score
//   - script_timestamps.csv: book_id, chapter, verse, begin_ts, end_ts and text, one row per verse
//   - word_timestamps.csv: book_id, chapter, verse, word_seq, begin_ts, end_ts and word, one row
//     per word
//   - char_timestamps.csv: book_id, chapter, verse, word_seq, char_seq, begin_ts, end_ts and
//     char, one row per character
//
// A file that cannot be written is logged as a warning, and the others are still written.
//
// # Running it alone
//
// The program in the main folder writes the files from the database of an earlier run that ran
// qa_align. It takes the request as YAML text:
//
//	go run ./cmd/output/timestamp_rpt/main "$(cat request.yaml)"
//
// Only a few parts of a request are needed:
//
//	is_new: false
//	dataset_name: N2ATGMLT
//	username: test_user
//	language_iso: atg
//	database:
//	  aws_s3: s3://Output/test_user/N2ATGMLT/arti/00001/database/N2ATGMLT.db
//
// The program reads the database of an earlier run: database.aws_s3 names its path in the output
// bucket, or database.file a local copy, which is moved, not copied. Like a full run, the
// program then saves the request, the log, the database and the outputs as a new run in the
// output bucket, and sends the notify_ok or notify_err messages. Under go test it does neither,
// unless courier.IsCourierTest is set. It needs the same environment variables as a full run.
package timestamp_rpt
