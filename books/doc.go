// Package books holds the facts about the books of the Bible that Arti needs: their USFM codes,
// order, testaments, chapter counts and names.
//
//   - [BookOT] and [BookNT] list the books of each testament in order, by USFM code, such as GEN
//     and MAT. [RequestedBooks] returns the books a request's testament section asks for.
//   - [BookSeqMap] gives each book's place in the Bible: 1 to 39 for the Old Testament, 41 to 67
//     for the New Testament, and 68 and above for the deuterocanonical books and the parts of a
//     USFM project that are not books, such as FRT (front matter) and GLO (glossary).
//     [Testament] uses it to say which testament a book is in.
//   - [BookChapterMap] gives the number of chapters in each book.
//   - [USFMBookId] turns a book name, as Bible Brain's older audio file names give it, into its
//     USFM code. It knows the English names, and those of several other languages.
//
// COV (Covenant, four chapters) is placed between the testaments, and counts as Old Testament: it
// is last in BookOT, and 40 in BookSeqMap.
package books
