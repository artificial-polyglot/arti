// Package precheck checks the text and audio files found for a request, before Arti reads them,
// and learns from each file's name what it holds.
//
// [ValidateFiles] does three things to the list of files:
//
//   - A single .zip file is unzipped, and its files take its place.
//   - Each file's kind is set from its name and extension: USX, USFM, a script spreadsheet, Bible
//     Brain plain text (.json), or audio (a Bible Brain audio
//     name, or .mp3 or .wav).
//   - Each name is parsed for its book, chapter, testament and media id, by the rules in the
//     README of package input. A book code that is not a standard code but a known variant, such
//     as PSM for PSA, is corrected; any other unknown code is an error.
//
// Files of books outside the request's testament are then left out.
//
// The same checks run in the web page before an upload ([ValidateFilesWASM]), so that a name Arti
// cannot read is reported before anything is uploaded.
package precheck
