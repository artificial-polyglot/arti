// Package diff compares a reference text with a transcript, and counts the differences. The
// reports, the filters and the validation of training all use it.
//
// # Two ways to compare
//
// diff-match-patch (github.com/sergi/go-diff) finds the differences between two texts quickly,
// as runs of equal, inserted and deleted text:
//
//   - [DiffMatchPatch] returns its differences, cleaned up so that they fall on natural
//     boundaries, and [DiffPrettyHtml] shows them as HTML. [IsMatch] reports whether two texts
//     differ only in spaces.
//   - [DiffConvert] returns them as this package's [Diff], and [DiffReplace] also turns a deleted
//     run followed by an inserted one into a replacement.
//
// Levenshtein alignment finds the fewest substitutions, deletions and insertions that turn one
// text into the other, one character or one word at a time. Its counts are the standard basis of
// the character error rate (CER) and the word error rate (WER):
//
//   - [CharLevenshtein] aligns the texts character by character, returning a [CDiff] for each.
//   - [WordLevenshtein] aligns them word by word, returning a [Diff] for each word.
//
// # The results
//
// A [Diff] is a run of text and what happened to it: equal, inserted (in the transcript only),
// deleted (in the reference only), or replaced (Text in the reference, Replace in the
// transcript). A [CDiff] is the same for one character. [Diff2CDiff] turns runs into
// characters.
//
// [Counts] adds up the hits, substitutions, deletions and insertions of a comparison ([Count],
// [CountDiff]). [Counts.ErrorRate] is the errors divided by the length of the reference: the CER
// when the counts are of characters.
package diff
