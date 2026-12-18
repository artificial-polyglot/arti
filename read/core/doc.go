// Package core decodes USX and USFM text into scripts, and splits scripts into words. It has no
// database and no file system, so it runs both in Arti (through package read) and in the web page
// in WebAssembly, where [ValidateTextFileWASM] reads each text file before it is uploaded, the
// same way the server will.
//
// # USX and USFM
//
// [USXParser] and [USFMParser] turn a book into scripts: one for each verse, and one for each
// heading, title or other paragraph whose style Arti keeps. Notes, cross references,
// introductions and other text that is not read aloud are left out. [USXDecodeBytes] and
// [USFMDecodeBytes] decode a file held in memory. AddChapterHeading then adds a script for the
// book's title before verse 1, and one before each chapter that reads the book's short name and
// the chapter number, as a chapter is announced in an audio Bible.
//
// # Words
//
// [WordParser] splits each script into tokens, each with a type:
//
//   - W, a word, including internal hyphens and apostrophes
//   - P, a punctuation character
//   - S, a run of white space
//   - V, a verse number written in braces, such as {5} or {5-6}
//
// It handles text in any script: combining marks, such as Indic vowel signs, stay with their
// letter; a zero width space separates words, as in Khmer, Thai and Burmese; invisible format
// characters, such as bidi marks and the zero width joiner and non-joiner, are removed
// ([StripIgnorable]); and a '|' typed for a letter
// becomes the palochka beside Cyrillic letters or a click letter beside Latin ones. Text it
// cannot read, such as a broken verse marker, is an error, not skipped.
package core
