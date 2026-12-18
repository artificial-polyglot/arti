// Package proofing_rpt writes the proofing report, which marks the words of the text that the
// audio may not support.
//
// The proofing report is a work in progress. It has tested extremely well in some situations, and
// not so well in others. At this time, the compare report (package compare_rpt) is preferred. The
// code is retained here for future work.
//
// A request writes it with
//
//	output:
//	  proofing_report: true
//
// The controller calls [Process]. The program in the main folder writes the report on its own;
// see Running it alone.
//
// # Shared with other packages
//
// Two functions of this package are used throughout Arti, and are not part of the work in
// progress. [SelectCharData] reads each verse's text with qa_align's times and scores, by verse,
// word and character. [AddASRTranscript] adds each verse's ASR transcript. The compare report
// and the training validation read their verses this way, and the filters expect verses read
// this way. The timestamp report uses SelectCharData.
//
// # How the report is made
//
// Where the compare report shows the differences between the text and the transcript, the
// proofing report shows the text itself, and marks each word by how well the audio supports it:
//
//   - Each word gets a score from qa_align's forced alignment of its characters. The transcript
//     is compared with the text, and characters of the text missing from the transcript get a
//     score of 0.
//   - Words that the transcript has and the text does not are put into the text where they were
//     heard, highlighted in orange.
//   - Words of the text with a low score are shaded in red, more strongly the lower the score.
//   - The silences between characters, words, verses and chapters are measured, and those longer
//     than the dataset's average for their kind are marked.
//
// Each row is one verse, with its lowest word score, its start time and duration, a Play button,
// its reference and its text. The page's Score Cutoff hides verses whose lowest score is above
// it, so that a reviewer sees only the verses most likely to have an error.
//
// # Output
//
// Process returns the HTML report and audio_file_urls.json, each chapter's audio file and its
// link, and records them in the database's outputs table.
//
// # Running it alone
//
// The program in the main folder writes the report from the database of an earlier run that
// holds the speech to text results. It takes the request as YAML text:
//
//	go run ./cmd/output/proofing_rpt/main "$(cat request.yaml)"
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
//
// The folders research and accuracy_test hold the analyses and tests used to measure how well the
// report finds reading errors.
package proofing_rpt
