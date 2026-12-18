// Package build makes the language tree that package search uses, db/language_tree.hjson, from
// the tables in its data folder:
//
//   - languoid.tab: the Glottolog family tree of languages, dialects and families
//   - iso-639-3.tab: the ISO 639-3 and ISO 639-1 codes of each language
//   - espeak.tab, mms_asr.tab, mms_lid.tab, mms_tts.tab, whisper.tab and omni_asr.tab: the
//     languages each AI tool supports
//
// It is run by its test, TestBuildLanguageTree, after a table changes:
//
//	cd utility/lang_tree/build
//	go test -run TestBuildLanguageTree
package build
