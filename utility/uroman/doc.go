// Package uroman romanizes text: it writes text in any script with the Latin letters a to z, so
// that it can be given to MMS forced alignment, whose model knows only those letters, and so that
// the reports can show a romanized form of each verse beside its own script.
//
// It runs uroman_stdio.py, which uses the Python uroman package (see
// https://github.com/isi-nlp/uroman), in the Python of FCBH_MMS_ADAPTER_PYTHON. The program
// stays running, and each line of text is sent to it and its romanized line read back (see
// package stdio_exec), so that the cost of starting Python is paid once.
//
//   - [NewUromanExec] starts the program, and [UromanExec.Transliterate] romanizes a line. With
//     useCache, a line already romanized is not sent again. The compare and proofing reports use
//     it.
//   - mms_align starts the program itself, with [ScriptPath].
//   - [EnsureUroman] fills the uroman column of the scripts table, if it is mostly empty. Only
//     legacy code uses it.
//
// Digits in any script become 0 to 9, and punctuation is kept. The language code passed to the
// program is not used: uroman_stdio.py does not give it to uroman, which can use it for a few
// language-specific rules, so text is romanized by its script alone.
package uroman
