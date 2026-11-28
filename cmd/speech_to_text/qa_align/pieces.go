package qa_align

import (
	"strings"

	"github.com/artificial-polyglot/arti/db"
	log "github.com/artificial-polyglot/arti/logger"
)

// With speech_to_text qa_align_phrases, each verse is transcribed in pieces cut at its phrases,
// not as one clip.  The model is trained on phrases, and when it hears a whole verse it sometimes
// drops a phrase; the training validation's "Verse with Gaps" CER shows that these pieces avoid it.
// The pieces cover the whole verse, so no audio is left out: a gap between phrases shorter than
// GapPieceSec is split at its middle, each phrase taking half, and a longer gap is a piece of its
// own with no text, so that anything said in it is transcribed.  This is the same cut as
// cutWithGaps in cmd/training/wav2vec2/validation.py.

const GapPieceSec = 1.0

// piece is one span of a verse's audio and the text expected in it.
type piece struct {
	BeginTS float64
	EndTS   float64
	Text    string
}

// hasPhrasesTable reports whether the database has the phrases table that training2 makes for
// sample_type phrase.
func hasPhrasesTable(conn db.DBAdapter) (bool, *log.Status) {
	var count int
	err := conn.DB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'phrases'`).Scan(&count)
	if err != nil {
		return false, log.Error(conn.Ctx, 500, err, "Error checking for the phrases table.")
	}
	return count > 0, nil
}

// selectChapterPhrases returns the phrases of each verse of a chapter, in order, by script_id.
func selectChapterPhrases(conn db.DBAdapter, bookId string, chapter int) (map[int64][]piece, *log.Status) {
	result := make(map[int64][]piece)
	query := `SELECT p.script_id, p.begin_ts, p.end_ts, p.text
		FROM phrases p JOIN scripts s ON s.script_id = p.script_id
		WHERE s.book_id = ? AND s.chapter_num = ?
		ORDER BY p.script_id, p.phrase_num`
	rows, err := conn.DB.Query(query, bookId, chapter)
	if err != nil {
		return result, log.Error(conn.Ctx, 500, err, "Error during selectChapterPhrases.")
	}
	defer rows.Close()
	for rows.Next() {
		var scriptId int64
		var p piece
		err = rows.Scan(&scriptId, &p.BeginTS, &p.EndTS, &p.Text)
		if err != nil {
			return result, log.Error(conn.Ctx, 500, err, "Error during selectChapterPhrases.")
		}
		if p.EndTS > p.BeginTS {
			result[scriptId] = append(result[scriptId], p)
		}
	}
	err = rows.Err()
	if err != nil {
		return result, log.Error(conn.Ctx, 500, err, "Error during selectChapterPhrases.")
	}
	return result, nil
}

// cutWithGaps cuts a verse at its phrases so that no audio of the verse is left out.  The first
// piece starts at the verse's begin_ts and the last ends at its end_ts, so the pieces cover the
// same audio as the whole-verse clip.  phrases must be in order.
func cutWithGaps(verseBegin, verseEnd float64, phrases []piece) []piece {
	var pieces []piece
	for i, p := range phrases {
		if i > 0 {
			prevEnd := phrases[i-1].EndTS
			gap := p.BeginTS - prevEnd
			if gap >= GapPieceSec {
				pieces = append(pieces, piece{BeginTS: prevEnd, EndTS: p.BeginTS})
			} else if gap > 0 {
				middle := (prevEnd + p.BeginTS) / 2
				pieces[len(pieces)-1].EndTS = middle
				p.BeginTS = middle
			}
		}
		pieces = append(pieces, p)
	}
	if len(pieces) > 0 {
		first := &pieces[0]
		if verseBegin < first.BeginTS {
			first.BeginTS = verseBegin
		}
		last := &pieces[len(pieces)-1]
		if verseEnd > last.EndTS {
			last.EndTS = verseEnd
		}
	}
	return pieces
}

// versePieces turns each verse into the clips to transcribe: its pieces when it has phrases, or
// the whole verse when it has none.  Each clip keeps the verse's fields, so the clips of one verse
// are consecutive and share its ScriptId.
func versePieces(verses []db.Audio, phrases map[int64][]piece) []db.Audio {
	var clips []db.Audio
	for _, v := range verses {
		ps, ok := phrases[v.ScriptId]
		if !ok || v.EndTS <= v.BeginTS {
			clips = append(clips, v)
			continue
		}
		for _, p := range cutWithGaps(v.BeginTS, v.EndTS, ps) {
			clip := v
			clip.BeginTS = p.BeginTS
			clip.EndTS = p.EndTS
			clip.Text = p.Text
			clips = append(clips, clip)
		}
	}
	return clips
}

// groupByVerse splits clips into runs that share a ScriptId, in order.
func groupByVerse(clips []db.Audio) [][]db.Audio {
	var groups [][]db.Audio
	for i, c := range clips {
		if i == 0 || c.ScriptId != clips[i-1].ScriptId {
			groups = append(groups, nil)
		}
		groups[len(groups)-1] = append(groups[len(groups)-1], c)
	}
	return groups
}

// mergePieceResults joins the results of a verse's pieces into one result for the verse, as if
// the verse had been transcribed whole: the transcripts are joined in order, and each piece's char
// times, which are relative to the piece, are made relative to verseBegin.  The space that joins
// two transcripts gets a transcript char too, timed from the end of one piece's last char to the
// start of the next one's first, with score 0 (probability 1), since the model did not produce it.
func mergePieceResults(verseBegin float64, clips []db.Audio, results []QAAlignResult) QAAlignResult {
	var merged QAAlignResult
	var transcripts []string
	for i, r := range results {
		offset := clips[i].BeginTS - verseBegin
		if t := strings.TrimSpace(r.Transcript); t != "" {
			if len(transcripts) > 0 && len(merged.TranscriptChars) > 0 && len(r.TranscriptChars) > 0 {
				last := merged.TranscriptChars[len(merged.TranscriptChars)-1]
				merged.TranscriptChars = append(merged.TranscriptChars,
					CharResult{Char: " ", Start: last.End, End: r.TranscriptChars[0].Start + offset})
			}
			transcripts = append(transcripts, t)
			for _, c := range r.TranscriptChars {
				c.Start += offset
				c.End += offset
				merged.TranscriptChars = append(merged.TranscriptChars, c)
			}
		}
		for _, c := range r.Alignment {
			c.Start += offset
			c.End += offset
			merged.Alignment = append(merged.Alignment, c)
		}
	}
	merged.Transcript = strings.Join(transcripts, " ")
	return merged
}
