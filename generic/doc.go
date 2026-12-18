// Package generic holds the types that several of Arti's packages share, so that they need not
// import each other: the rows of the core tables, input files, verse references, the verses that
// the reports compare, and the audio a report plays.
//
// It imports nothing that touches the database or the file system's drivers, so that package
// read/core can use it in the WebAssembly build that runs in the web page.
//
// # The types
//
//   - [Script] and [Word]: rows of the scripts and words tables (package db names them db.Script).
//   - [InputFile]: one text or audio file of a request, as package input finds it and package
//     precheck reads its name.
//   - [VerseRef]: a Bible reference, such as MAT 5:3, MAT 5:3-6 or MAT 5:3-6:2, and its
//     [VerseRef.UniqueKey] and [VerseRef.Description].
//   - [Verse2], [Word2] and [Char2]: a verse with its words and characters, their times and
//     scores from qa_align, and its transcript. The compare and proofing reports read them (see
//     proofing_rpt.SelectCharData). All their times are in seconds from the start of the
//     chapter's audio file.
//   - [Pair]: a verse's text and its transcript, with the differences between them, as the
//     compare report shows it.
//   - [AudioFile]: the audio a report plays for a chapter, and [OutputAudioFiles], which writes
//     the list as audio_file_urls.json.
//
// # Padding
//
// [AudioPadSec], [PadBegin] and [PadEnd] set how much audio is kept on each side of a verse or
// phrase when it is cut for training or speech to text, so that training and speech to text hear
// the same lead-in and tail-off, and neighbouring samples never overlap.
package generic
