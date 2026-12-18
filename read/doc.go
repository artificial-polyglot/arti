// Package read reads the text of a request into the database: the scripts table, one row per
// verse or script line, and, when the request asks for words, the words table.
//
// The controller picks a reader by the kind of the text files, which package precheck sets from
// their names:
//
//   - USX: [USXParser]
//   - USFM: [USFMParser]
//   - a script spreadsheet (.xlsx, .xlsm): package script_reader. With detail verses,
//     [ScriptVersifier] then splits the script lines into verses at their verse numbers.
//   - Bible Brain plain text (.json): [DBPTextReader], or [DBPTextEditReader], which adds the
//     book titles and chapter headings from the same Bible's USX
//   - CSV: [CSVReader], an older format
//
// With detail words, [WordParser] then splits each verse into words: words, punctuation, spaces
// and verse numbers, each a row of the words table in order.
//
// # Shared with the web page
//
// The decoding of USX, USFM and words is in package core, which has no database or file system,
// so that the web page can run it in WebAssembly before an upload and report a text error
// before a run starts. The readers here read the files, call core, and store the results.
package read
