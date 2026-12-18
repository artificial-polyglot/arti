// Package script_reader reads a recording script, a spreadsheet with one row per script line,
// into the scripts table.
//
// Each row gives a book, a chapter, a verse (or << for a heading), a line number and the text,
// and may give the speaking character and the actor. The columns are found by their headings in
// the first row. A spreadsheet whose columns cannot be found that way is read with the request's
// sheet_columns, and its first row is taken to be the first one with a real book and chapter.
//
// Only books in the request's testament are read. When a verse is spread over several lines, the
// second and later lines get a letter, as in 5, 5a, 5b, so that each line stays its own script.
//
// .xlsx and .xlsm files are read in Go. The older .xls format is read by excel_xlrd.py, with the
// Python package xlrd, but package precheck does not yet accept .xls files.
package script_reader
