// Package search finds, for any language, the closest related language that an AI tool supports.
//
// Speech to text, text to speech and language identification models exist for only a small part
// of the world's languages. For a language they do not support, a related language that they do
// support is the next best choice. The languages are arranged in the Glottolog family tree, and
// each is marked with the tools that support it:
//
//   - espeak: eSpeak NG text to speech
//   - mms_asr, mms_lid, mms_tts: Meta MMS speech to text, language identification and text to
//     speech
//   - whisper: OpenAI Whisper speech to text
//   - omni_asr: Meta Omnilingual speech to text
//
// [LanguageTree.Search] starts at the language, looks among its descendants for languages the
// tool supports, then climbs to its parent and looks among the parent's descendants, and so on
// up the tree, keeping the closest ones found. Closeness is a simple count of the steps through
// the tree. It returns the language codes found, several when they are equally close, and the
// distance. [LanguageTree.DetailSearch] returns the languages themselves.
//
// The tree is built into the program (db/language_tree.hjson, made by package build), so it
// needs no files or network.
//
// Arti uses [CheckLanguage] when qa_align runs an MMS model, to choose an MMS language for a
// language MMS does not have.
package search
