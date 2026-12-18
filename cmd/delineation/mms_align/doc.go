// Package mms_align is Arti's standard forced alignment: it finds where each verse, word and
// character of the text is spoken in the audio.
//
// A request uses it with
//
//	timestamps:
//	  mms_align: true
//
// The controller uses [MMSAlign] after the text and audio are read. Training, speech to text and
// the reports all depend on its times and scores.
//
// # How it works
//
// The alignment uses Meta's base MMS model, trained on over 1,000 languages, through the forced
// alignment built into torchaudio (MMS_FA). That model knows only Latin letters, so the text is
// first romanized with uroman, and then lowercased with everything but the letters a to z and
// the apostrophe removed, as torchaudio's documentation describes. A word written in digits is
// written out as a number in English words. So text in any script can be aligned without a
// trained model.
//
// Each chapter's audio file is converted to WAV, and its whole text is aligned in one pass by
// mms_align.py, a Python process that stays open for the run. An audio file that holds one script
// line is aligned with that line's text.
//
// # What is computed
//
//   - Each character gets a begin and end time, and a score from 0 to 1 of how well the audio
//     matches it.
//   - Each word's times are those of its first and last characters, and its score is the
//     geometric mean of its characters' scores, so one confident character cannot hide several
//     badly aligned ones.
//   - Each verse's score is the geometric mean of its words' scores.
//
// A word that gets no characters, such as a footnote reference that uroman reduces to nothing,
// is given a zero-length time at the end of the word before it.
//
// # Verse times
//
// A verse gets two pairs of times. For training and speech to text, its audio begins a padding
// of 0.2 seconds before its first word and ends 0.2 seconds after its last, limited to half the
// pause to the neighbouring verse, so that the model hears the whole verse and little of its
// neighbours. Phrase samples in training are padded by the same rule. For playing in the
// reports, each verse runs from the midpoint of the pause before it to the midpoint of the pause
// after it, the first from the start of the file and the last to its end, so that no audio is
// left out. [PadVerses] lets chapter_align pad its verses by the same rule.
//
// # Output
//
// The times and scores are written to the run's database: the scripts table for verses, the
// words table for words, and the chars table for characters. The scores are used to keep likely
// errors out of training (see package wav2vec2) and by the missing words filter (see package
// filters).
//
// # Environment
//
//   - FCBH_MMS_ADAPTER_PYTHON: the Python that runs mms_align.py and uroman
//   - FCBH_DATASET_TMP: where the WAV files are made, in a folder removed at the end
//   - GOPROJ: the root of the repository, where mms_align.py is found
package mms_align
