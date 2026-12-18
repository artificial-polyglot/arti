package diff

import (
	"strings"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// Operation is what happened to a run of text: equal, insert, delete or replace.
type Operation int

// The operations of a Diff or CDiff.
const (
	OpEqual Operation = iota
	OpInsert
	OpDelete
	OpReplace
)

// String returns the operation's name, such as "insert".
func (op Operation) String() string {
	switch op {
	case OpEqual:
		return "equal"
	case OpInsert:
		return "insert"
	case OpDelete:
		return "delete"
	case OpReplace:
		return "replace"
	default:
		return "unknown"
	}
}

// Diff is a run of text and its Operation. Text is the reference text, or for an insert the
// transcript's text; for a replace, Replace is the transcript's text.
type Diff struct {
	Type    Operation
	Text    string
	Replace string
}

// CDiff is one character and its Operation. For a replace, Replace is the transcript's character.
type CDiff struct {
	Type    Operation
	Char    rune
	Replace rune
}

func charDiff(refText string, asrText string) []CDiff {
	var result []CDiff
	diffs := DiffReplace(refText, asrText)
	//diffs := DiffConvert(refText, asrText)
	for _, df := range diffs {
		text := []rune(df.Text)
		replace := []rune(df.Replace)
		if df.Type == OpReplace && len(replace) != len(text) {
			panic("CharDiff: replace/text rune length mismatch")
		}
		for i := range text {
			if text[i] != ' ' || df.Type == OpInsert {
				var cdiff CDiff
				if df.Type == OpReplace {
					if len(replace) != len(text) {
						panic("CharDiff: replace/text rune length mismatch")
					}
					cdiff = CDiff{Type: df.Type, Char: text[i], Replace: replace[i]}
				} else {
					cdiff = CDiff{Type: df.Type, Char: text[i]}
				}
				result = append(result, cdiff)
			}
		}
	}
	return result
}

// DiffConvert compares refText with asrText by diff-match-patch, and returns the differences as
// Diffs, without replaces.
func DiffConvert(refText string, asrText string) []Diff {
	diffs := DiffMatchPatch(refText, asrText)
	return Convert2Diff(diffs)
}

// Convert2Diff converts diff-match-patch differences to Diffs.
func Convert2Diff(diffs []diffmatchpatch.Diff) []Diff {
	var result []Diff
	for _, diff := range diffs {
		switch diff.Type {
		case diffmatchpatch.DiffEqual:
			result = append(result, Diff{Type: OpEqual, Text: diff.Text})
		case diffmatchpatch.DiffInsert:
			result = append(result, Diff{Type: OpInsert, Text: diff.Text})
		case diffmatchpatch.DiffDelete:
			result = append(result, Diff{Type: OpDelete, Text: diff.Text})
		}
	}
	return result
}

// DiffReplace compares refText with asrText by diff-match-patch. A deleted run followed by an
// inserted one becomes a replace of their common length, with the rest of the longer one left
// as a delete or an insert.
func DiffReplace(refText string, asrText string) []Diff {
	var result []Diff
	diffs := DiffMatchPatch(refText, asrText)
	var priorDelete string
	for _, diff := range diffs {
		switch diff.Type {
		case diffmatchpatch.DiffEqual:
			if priorDelete != "" {
				result = append(result, Diff{Type: OpDelete, Text: priorDelete})
				priorDelete = ""
			}
			result = append(result, Diff{Type: OpEqual, Text: diff.Text})
		case diffmatchpatch.DiffInsert:
			if priorDelete != "" {
				priorDel := []rune(priorDelete)
				diffTxt := []rune(diff.Text)
				if len(priorDel) == len(diffTxt) {
					result = append(result, Diff{Type: OpReplace, Text: priorDelete, Replace: diff.Text})
				} else {
					minSize := min(len(priorDel), len(diffTxt))
					result = append(result, Diff{Type: OpReplace, Text: string(priorDel[:minSize]),
						Replace: string(diffTxt[:minSize])})
					if len(priorDel) > minSize {
						result = append(result, Diff{Type: OpDelete, Text: string(priorDel[minSize:])})
					} else {
						result = append(result, Diff{Type: OpInsert, Text: string(diffTxt[minSize:])})
					}
				}
				priorDelete = ""
			} else {
				result = append(result, Diff{Type: OpInsert, Text: diff.Text})
			}
		case diffmatchpatch.DiffDelete:
			if priorDelete != "" {
				result = append(result, Diff{Type: OpDelete, Text: priorDelete})
			}
			priorDelete = diff.Text
		}
	}
	if priorDelete != "" {
		result = append(result, Diff{Type: OpDelete, Text: priorDelete})
	}
	return result
}

// DiffMatchPatch compares refText with asrText, trimmed of leading and trailing space, and moves
// the differences to natural boundaries, such as between words.
func DiffMatchPatch(refText string, asrText string) []diffmatchpatch.Diff {
	diffMatch := diffmatchpatch.New()
	refText = strings.TrimSpace(refText)
	asrText = strings.TrimSpace(asrText)
	diffs := diffMatch.DiffMain(refText, asrText, false)
	diffs = diffMatch.DiffCleanupSemanticLossless(diffs)
	//diffs = diffMatch.DiffCleanupSemantic(diffs)
	//diffs = diffMatch.DiffCleanupEfficiency(diffs)
	//diffs = diffMatch.DiffCleanupMerge(diffs)
	return diffs
}

// DiffPrettyHtml shows diff-match-patch differences as HTML, inserts and deletes highlighted.
func DiffPrettyHtml(diffs []diffmatchpatch.Diff) string {
	diffMatch := diffmatchpatch.New()
	return diffMatch.DiffPrettyHtml(diffs)
}

// IsMatch reports whether diff-match-patch differences are only spaces.
func IsMatch(diffs []diffmatchpatch.Diff) bool {
	for _, diff := range diffs {
		if diff.Type == diffmatchpatch.DiffInsert || diff.Type == diffmatchpatch.DiffDelete {
			if len(strings.TrimSpace(diff.Text)) > 0 {
				return false
			}
		}
	}
	return true
}

// Diff2CDiff splits Diffs into one CDiff per character. Spaces in the reference are left out, so
// that each CDiff that is not an insert is a character of the reference's words.
func Diff2CDiff(diffs []Diff) []CDiff {
	var result []CDiff
	for _, df := range diffs {
		text := []rune(df.Text)
		replace := []rune(df.Replace)
		for i := range text {
			if text[i] == ' ' && df.Type != OpInsert {
				continue // spaces aren't in wd.Chars, so they must not count as reference positions
			}
			cdiff := CDiff{Type: df.Type, Char: text[i]}
			if df.Type == OpReplace && i < len(replace) {
				cdiff.Replace = replace[i]
			}
			result = append(result, cdiff)
		}
	}
	return result
}

// Deprecated: nothing in Arti uses this; it is kept for now and may be removed.
func ReadableDiff(diffs []Diff) string {
	var result []string
	for _, df := range diffs {
		switch df.Type {
		case OpEqual:
			result = append(result, "{=}")
		case OpInsert:
			result = append(result, "{+}")
		case OpDelete:
			result = append(result, "{-}")
		case OpReplace:
			result = append(result, "{-r}")
		}
		result = append(result, df.Text)
		if df.Type == OpReplace {
			result = append(result, "{+r")
			result = append(result, df.Replace)
		}
	}
	return strings.Join(result, "")
}
