// Package sequence_align gives each character of a reference text a time in the audio, from the
// timed characters of a transcript of that audio.
//
// qa_align uses it after speech to text and forced alignment have given times to the characters
// the model heard, which may differ from the text:
//
//  1. [Align] pairs the characters of the text with those of the transcript, using
//     diff-match-patch. A character of the text the transcript does not have is paired with
//     nothing.
//  2. Each paired character of the text takes the time and score of its transcript character.
//  3. [InterpolateTimestamps] spreads the characters the transcript did not have evenly over the
//     time between their neighbours.
//
// Despite its name, [TimedChar].Error holds the character's score, a probability from 0 to 1. A
// character the transcript did not have gets 1. The proofing report finds missing characters in
// other ways, and this scoring was validated against planted errors, so it is kept as it is.
package sequence_align
