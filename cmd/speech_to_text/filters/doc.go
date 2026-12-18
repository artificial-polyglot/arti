// Package filters removes differences between a transcript and its text that speech to text most
// likely caused, so that the differences left are the reader's.
//
// A transcript differs from the text for two reasons: the reader made an error, or speech to text
// did. Only the first kind matters to a reviewer. The filters look for the second kind, and change
// the transcript back to the text where they find it.
//
// # Running the filters
//
// [RunFilters] runs the filters that the request's stt_filters section turns on, in the order
// below. The compare report and the training validation call it. [AnyOn] reports whether any
// filter is on. For example:
//
//	stt_filters:
//	  space_hyphen: true
//	  fa_boundary: true
//	  char_pairs: true
//	  hallucinations: true
//	  missing_words: true
//
// The filters change only the copy of the transcripts that RunFilters returns. The database keeps
// what the models produced. RunFilters also returns [Results], a record of every change each filter
// made and why. [WriteReport] writes them as an HTML filter report, with the number of differences
// left after each filter.
//
// The filters have no program of their own. To try them on an earlier run, run the compare
// report's program alone (see package compare_rpt) with the stt_filters to try.
//
// The verses given to RunFilters must have qa_align's character times and the ASR transcripts, as
// proofing_rpt's SelectCharData and AddASRTranscript return them.
//
// # Spaces and hyphens (space_hyphen)
//
// Speech to text often joins two words, splits one word in two, or writes a hyphen as a space or
// leaves it out. Where part of the transcript differs from the text only in its spaces and
// hyphens, it is given the text's version. This runs first, so that the other filters compare the
// same words.
//
// # Alignment boundaries (fa_boundary)
//
// When forced alignment puts the boundary between two verses too early, the end of one verse is
// heard in the next verse's audio. The first verse's transcript is missing its last letters, and
// the next verse's transcript begins with them. A boundary that is too late does the opposite.
// When the letters missing from one verse are exactly the extra letters in the other, the letters
// are moved back to their own verse, and the play boundary between the two verses is moved by the
// time those letters take to read. A match on both sides is required, because that is what tells
// a boundary error apart from a reader who really repeated or left out words. The comparison is by
// letters, not words, because the boundary is often inside a word.
//
// # Character pairs (char_pairs)
//
// Speech to text often writes one character for another that sounds the same, and in some
// languages the spelling itself varies. Across the whole dataset, the filter counts how often each
// character of the text is written as each other character. A pair that replaces more than 5% of
// a character's occurrences, and is seen at least 3 times, is treated as a spelling difference,
// not an error, and is changed back to the text's character. Three kinds of difference are
// changed back however often they occur:
//
//   - A letter written with or without a diacritic, such as é for e.
//   - Vowels listed as equivalent, such as the long and short i of the Bengali script. Each pair
//     should be confirmed by someone who knows the script.
//   - A single added or missing character that can be ignored, such as the Bengali virama.
//
// # Hallucinations (hallucinations)
//
// A trained model sometimes writes whole words that were never spoken. If a reader really did say
// extra words, forced alignment had to fit the text around them, so that part of the text takes
// longer to read than expected. The filter measures this spare time, both near the added words and
// across the whole verse. Added words are kept when there is time for at least half of them, and
// when that is more spare time than 90% of the verses in the dataset have. Otherwise they are
// removed. Added words that are really a word of the text read in another order, or misspelled,
// are kept. So are additions of fewer than 3 letters, which are not judged.
//
// # Missing words (missing_words)
//
// A word of the text can be missing from the transcript because the reader left it out, or
// because the trained model did not hear it. The trained model cannot tell these apart, because it
// made the transcript. So the filter uses the forced alignment done earlier by mms_align, with a
// different model, the base MMS model, on the same audio. When a word really is missing from the
// audio, that model has nowhere to put it, and gives it a score near 0. A word scoring 0.2 or less
// is confirmed as missing, and stays in the report as a reading error. A word with a higher score
// was most likely spoken, so it is put back into the transcript. Only whole missing words are
// checked, and words containing digits are skipped, because neither model can align digits that
// the reader says as words.
package filters
