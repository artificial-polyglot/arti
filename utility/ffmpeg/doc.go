// Package ffmpeg converts and measures audio files with the ffmpeg and ffprobe programs, which
// must be installed where Arti runs (they are in Arti's Docker image).
//
//   - [ConvertMp3ToWav] converts an audio file to the form the speech models take: WAV, 16-bit
//     samples, 16,000 samples a second, one channel. A file already converted is not converted
//     again. mms_align, chapter_align, wav2vec2 training and qa_align all use it.
//   - [GetAudioDuration] returns an audio file's length in seconds, from ffprobe, or, when ffprobe
//     does not give it, by decoding the whole file.
//   - [ChopByTimestamp] cuts an audio file into one file per verse. Only the older speech to text
//     in legacy uses it.
package ffmpeg
