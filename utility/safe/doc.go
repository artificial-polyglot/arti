// Package safe holds small functions that read verse numbers and join text without failing on
// unexpected input, in any writing system.
//
//   - [DigitValue] returns the value of a decimal digit in any script, such as Arabic-Indic,
//     Devanagari or Bengali.
//   - [SafeVerseNum] reads the number at the start of a verse string, such as 12 from "12a" or
//     from "12-14", in any script's digits, and returns 0 when there is none.
//   - [SafeStringJoin] joins pieces of text with a space between words, but not before closing
//     punctuation or after opening punctuation, and keeps the spaces already there.
package safe
