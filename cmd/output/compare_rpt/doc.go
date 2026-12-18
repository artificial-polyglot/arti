// Package compare_rpt writes the compare report: an HTML page that lists every verse whose
// transcript differs from its text, for a reviewer to work through while listening to the audio.
//
// A request writes it with
//
//	output:
//	  compare_report: true
//
// The controller calls [Process]. The program in the main folder writes the report on its own;
// see Running it alone.
//
// # Input
//
// The report reads the run's database: the text and qa_align's results for each verse, through
// proofing_rpt's SelectCharData and AddASRTranscript. The filters that the request's stt_filters
// section turns on run first (see package filters), so the transcripts compared are the filtered
// ones. The database itself is not changed.
//
// # The comparison
//
// Each verse's text is compared character by character with its transcript, with diff-match-patch.
// A verse is listed when one of its differences is longer than 2 characters, which keeps
// single-letter spelling variations out of the report. The text and transcript are also
// transliterated into Latin letters with uroman and compared again, for a reviewer who cannot
// read the language's own script.
//
// # The report
//
// Each row is one verse: its line number, the length of its largest difference, a Play button,
// its reference, and the text comparison. Characters in red are in the text only, and characters
// in green are in the transcript only. Rows are first sorted by the length of their largest
// difference, so the most likely reading errors come first. Sorting on the line number puts them
// back in Bible order. The page's controls set the playing speed, the highlight (Character, Word
// or Off), whether headings are hidden, and whether uroman is shown.
//
// The audio plays directly from the input bucket, through signed links that last 7 days.
//
// # Karaoke
//
// While a verse plays, its text comparison is highlighted as it is heard. The times come from
// transcript_chars_qa_align, which qa_align fills with the time each character of the transcript
// was heard. They are the times of what was heard, so the highlight stays in step with the audio
// even where the reading differs from the text. Characters that the filters added are given times
// between their neighbours, and text missing from the audio is outlined as skipped when the
// highlight passes it. Clicking a character plays the verse from that point. The page's script is
// karaoke.js, embedded in the report. A database made before transcript_chars_qa_align existed
// gives a report without karaoke.
//
// # Output
//
// Process returns these files, and records them in the database's outputs table:
//
//   - {dataset}_Compare.html: the compare report
//   - {dataset}_Pairs.json: the same comparison as JSON, for anyone who wants to build their
//     own report
//   - audio_file_urls.json: each chapter's audio file and its signed link
//   - the filter report, when any filter is on (see package filters)
//
// All but audio_file_urls.json, which goes to a temporary folder, are written to
// FCBH_DATASET_TMP.
//
// # Running it alone
//
// The program in the main folder writes the report from the database of an earlier run that
// holds the speech to text results, for example to try other filters without running speech to
// text again. It takes the request as YAML text:
//
//	go run ./cmd/output/compare_rpt/main "$(cat request.yaml)"
//
// Only a few parts of a request are needed:
//
//	is_new: false
//	dataset_name: N2ATGMLT
//	username: test_user
//	language_iso: atg
//	database:
//	  aws_s3: s3://Output/test_user/N2ATGMLT/arti/00001/database/N2ATGMLT.db
//	stt_filters:
//	  space_hyphen: true
//	  fa_boundary: true
//	  char_pairs: true
//	  hallucinations: true
//	  missing_words: true
//
// The program reads the database of an earlier run: database.aws_s3 names its path in the output
// bucket, or database.file a local copy, which is moved, not copied. Like a full run, the
// program then saves the request, the log, the database and the outputs as a new run in the
// output bucket, and sends the notify_ok or notify_err messages. Under go test it does neither,
// unless courier.IsCourierTest is set. It needs the same environment variables as a full run.
//
// main_test.go in the main folder builds this request for the last run of each dataset it lists,
// to review changes to the report.
package compare_rpt
