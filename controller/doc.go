// Package controller runs one Arti job: it reads a request, runs the modules that the request
// asks for in a fixed order, and delivers the results.
//
// Arti is made of modules, each doing one task, such as reading USX, forced alignment, training,
// speech to text or a report. Every module reads its input from the run's SQLite database and
// writes its output to the same database. The controller decides which modules run, gives each
// the database and the request, and collects the files they write.
//
// # Starting a job
//
// [NewController] takes the request as YAML, and [Controller.ProcessV2] runs it. The programs
// that start jobs call these: Docker/main.go on a GPU server, and in older setups the API and
// queue servers in the folders below. [CLIProcessEntry] runs a job from the command line (cmd/arti2_cli and the tests),
// and also leaves a copy of the database, as a .sqlite file, beside the output files in
// FCBH_DATASET_TMP.
//
// # The sequence
//
// The controller has a prescribed sequence of steps. At each step it runs the module that the
// request chooses, or skips the step if the request asks for none. The request chooses which
// modules run, but not their order:
//
//  1. Decode and validate the request (see packages decode and validate).
//  2. Open the run's database: a new one, or one saved by an earlier run (database.aws_s3).
//  3. Read the text: USX, USFM, a script, or Bible Brain's plain text (see packages read and
//     script_reader).
//  4. Read the audio, and record its files in the database.
//  5. Timestamps: mms_align, chapter_align, or those published in Bible Brain (see packages
//     mms_align and chapter_align).
//  6. Training, unless the dataset already has a model (see package wav2vec2).
//  7. Speech to text with qa_align, then the validation report (see packages qa_align and
//     validation).
//  8. Output: the compare report, the proofing report and the timestamp data (see packages
//     compare_rpt, proofing_rpt and timestamp_rpt).
//
// A request may leave out the steps whose results its saved database already holds, for example
// to rerun speech to text and the reports without reading the text and aligning the audio again.
// The controller also still offers some older options, such as the original MMS speech to text
// and MMS adapter training, whose code is in the legacy folder.
//
// # Delivering the results
//
// When the job ends, whether it succeeded or failed, the controller saves the request, the log,
// the database and every output file to the output bucket as a new run, and sends the notify_ok
// or notify_err messages (see package courier). If a job runs much longer than expected, the
// notify_err addresses are told that it is still running.
package controller
