package mms_align

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/artificial-polyglot/arti/db"
	"github.com/artificial-polyglot/arti/generic"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/utility/fa"
	"github.com/artificial-polyglot/arti/utility/ffmpeg"
	"github.com/artificial-polyglot/arti/utility/stdio_exec"
	"github.com/artificial-polyglot/arti/utility/uroman"
	"github.com/divan/num2words"
	"golang.org/x/text/unicode/norm"
)

type mmsAlign_Input struct {
	AudioFile string   `json:"audio_file"`
	NormWords []string `json:"words"`
}

type word struct {
	verseStr string
	scriptId int64
	wordId   int64
	wordSeq  int
	word     string
	uroman   string
}

// MMSAlign aligns a dataset's text with its audio files. See the package comment.
type MMSAlign struct {
	ctx      context.Context
	conn     db.DBAdapter // This database adapter must contain the text to be processed
	lang     string
	sttLang  string
	tempDir  string
	uroman   *stdio_exec.StdioExec
	mmsAlign *stdio_exec.StdioExec
}

// NewMMSAlign returns an MMSAlign for the text in conn, in the language lang, which chooses
// uroman's romanization. sttLang, the request's alt_language, is kept but not used.
func NewMMSAlign(ctx context.Context, conn db.DBAdapter, lang string, sttLang string) MMSAlign {
	var m MMSAlign
	m.ctx = ctx
	m.conn = conn
	m.lang = lang
	m.sttLang = sttLang
	return m
}

// ProcessFiles aligns each audio file with its text and writes the times and scores to the
// database. The files must already be in the folders that they name.
func (m *MMSAlign) ProcessFiles(files []generic.InputFile) *log.Status {
	var err error
	m.tempDir, err = os.MkdirTemp(os.Getenv(`FCBH_DATASET_TMP`), "mms_fa_")
	if err != nil {
		return log.Error(m.ctx, 500, err, `Error creating temp dir`)
	}
	defer os.RemoveAll(m.tempDir)
	var status *log.Status
	m.uroman, status = stdio_exec.NewStdioExec(m.ctx, os.Getenv(`FCBH_MMS_ADAPTER_PYTHON`), uroman.ScriptPath(), "-l", m.lang)
	if status != nil {
		return status
	}
	defer m.uroman.Close()
	pythonScript := filepath.Join(os.Getenv("GOPROJ"), "cmd/delineation/mms_align/mms_align.py")
	m.mmsAlign, status = stdio_exec.NewStdioExec(m.ctx, os.Getenv(`FCBH_MMS_ADAPTER_PYTHON`), pythonScript)
	if status != nil {
		return status
	}
	defer m.mmsAlign.Close()
	for _, file := range files {
		log.Info(m.ctx, "MMS Align", file.BookId, file.Chapter)
		status = m.processFile(file)
		if status != nil {
			return status
		}
	}
	return status
}

// processFile will process one audio file through mms forced alignment
func (m *MMSAlign) processFile(file generic.InputFile) *log.Status {
	var status *log.Status
	var faInput mmsAlign_Input
	faInput.AudioFile, status = ffmpeg.ConvertMp3ToWav(m.ctx, m.tempDir, file.FilePath())
	if status != nil {
		return status
	}
	var wordList []word
	if file.ScriptLine == "" {
		faInput.NormWords, wordList, status = m.prepareText(file.BookId, file.Chapter)
	} else {
		faInput.NormWords, wordList, status = m.prepareScriptLineText(file.ScriptLine)
	}
	if status != nil {
		return status
	}
	content, err := json.Marshal(faInput)
	if err != nil {
		return log.Error(m.ctx, 500, err, `Error marshalling json`)
	}
	// development
	//err2 := os.WriteFile("engweb_fa_inp.json", content, 0644)
	//if err2 != nil {
	//	panic(err2)
	//}
	response, status := m.mmsAlign.Process(string(content))
	if status != nil {
		return status
	}
	// development
	//fmt.Println(len(wordList)) // temp
	//err = os.WriteFile("engweb_fa_out.json", []byte(response), 0644)
	//if err != nil {
	//	panic(err)
	//}
	status = m.processPyOutput(file, wordList, response)
	return status
}

func (m *MMSAlign) prepareText(bookId string, chapter int) ([]string, []word, *log.Status) {
	var textList []string
	var refList []word
	var dbWords, status = m.conn.SelectWordsByBookChapter(bookId, chapter)
	if status != nil {
		return textList, refList, status
	}
	for _, wd := range dbWords {
		var ref word
		ref.verseStr = wd.VerseStr
		ref.scriptId = int64(wd.ScriptId)
		ref.wordId = int64(wd.WordId)
		ref.wordSeq = wd.WordSeq
		ref.word = norm.NFC.String(wd.Word)
		uRoman, status2 := m.uroman.Process(ref.word)
		if status2 != nil {
			return textList, refList, status2
		}
		word := m.convertNum2Words(uRoman) // This does NOT handle isolated digits, only whole word numbers
		word = m.normalizeURoman(word)
		ref.uroman = word
		refList = append(refList, ref)
		textList = append(textList, word)
	}
	if len(textList) != len(refList) {
		status = log.ErrorNoErr(m.ctx, 500, "mms_align.prepareText created lists of different sizes", len(textList), len(refList))
	}
	return textList, refList, status
}

func (m *MMSAlign) prepareScriptLineText(scriptLine string) ([]string, []word, *log.Status) {
	var textList []string
	var refList, status = m.selectWordsByScriptLine(scriptLine)
	if status != nil {
		return textList, refList, status
	}
	for i := range refList {
		refList[i].word = norm.NFC.String(refList[i].word)
		uRoman, status2 := m.uroman.Process(refList[i].word)
		if status2 != nil {
			return textList, refList, status2
		}
		word := m.convertNum2Words(uRoman) // This does NOT handle isolated digits, only whole word numbers
		word = m.normalizeURoman(word)
		refList[i].uroman = word
		textList = append(textList, word)
	}
	if len(textList) != len(refList) {
		status = log.ErrorNoErr(m.ctx, 500, "mms_align.prepareText created lists of different sizes", len(textList), len(refList))
	}
	return textList, refList, status
}

func (m *MMSAlign) selectWordsByScriptLine(scriptLine string) ([]word, *log.Status) {
	var results []word
	var query = `SELECT s.verse_str, w.script_id, w.word_id, w.word_seq, w.word
		FROM words w JOIN scripts s ON w.script_id = s.script_id
		WHERE w.ttype = 'W' AND s.script_num = ? ORDER BY w.word_id`
	rows, err := m.conn.DB.Query(query, scriptLine)
	if err != nil {
		return results, log.Error(m.ctx, 500, err, query)
	}
	defer rows.Close()
	for rows.Next() {
		var rec word
		err = rows.Scan(&rec.verseStr, &rec.scriptId, &rec.wordId, &rec.wordSeq, &rec.word)
		if err != nil {
			return results, log.Error(m.ctx, 500, err, query)
		}
		results = append(results, rec)
	}
	err = rows.Err()
	if err != nil {
		log.Warn(m.ctx, err, query)
	}
	return results, nil
}

func (m *MMSAlign) convertNum2Words(text string) string {
	for _, ch := range []rune(text) {
		if !unicode.IsDigit(ch) && ch != '.' && ch != ',' && ch != '-' {
			return text
		}
	}
	num, _ := strconv.Atoi(text)
	return num2words.Convert(num)
}

// normalizeURoman is taken precisely from torchaudio documentation
func (m *MMSAlign) normalizeURoman(text string) string {
	text = strings.ToLower(text)
	text = strings.ReplaceAll(text, "\u2019", "'")
	re1 := regexp.MustCompile("[^a-z' ]")
	text2 := re1.ReplaceAllString(text, " ")
	re2 := regexp.MustCompile(" +")
	text2 = re2.ReplaceAllString(text2, " ")
	// This line is only to be used when doing one word at a time
	// It is needed to maintain the word alignment.
	text2 = strings.ReplaceAll(text2, " ", "")
	if text2 != text {
		log.Warn(m.ctx, "Changed:", text, " To:", text2)
	}
	return strings.TrimSpace(text2)
}

type mmsAlignResult struct {
	Ratio      float64        `json:"ratio"`
	Dictionary map[string]int `json:"dictionary"`
	Tokens     [][][]float64  `json:"tokens"`
}

func (m *MMSAlign) processPyOutput(file generic.InputFile, wordRefs []word, response string) *log.Status {
	var status *log.Status
	var mmsAlign mmsAlignResult
	err := json.Unmarshal([]byte(response), &mmsAlign)
	if err != nil {
		return log.Error(m.ctx, 500, err, `Error unmarshalling json`)
	}
	var tokenDict = make(map[int]rune)
	for chr, token := range mmsAlign.Dictionary {
		tokenDict[token] = []rune(chr)[0]
	}
	var ok bool
	var faWords [][]generic.Char
	for _, wd := range mmsAlign.Tokens {
		var word []generic.Char
		for _, ch := range wd {
			var char generic.Char
			token := int(ch[0])
			char.Start = ch[1] * mmsAlign.Ratio
			char.End = ch[2] * mmsAlign.Ratio
			char.Score = ch[3]
			char.Uroman, ok = tokenDict[token]
			if !ok {
				log.Warn(m.ctx, "Character not found in tokenDict", token)
			}
			word = append(word, char)
		}
		faWords = append(faWords, word)
	}
	if len(faWords) != len(wordRefs) {
		return log.ErrorNoErr(m.ctx, 400, "Num words input to mms_align:", len(wordRefs), ", num timestamps returned:", len(faWords))
	}
	var words []db.Audio
	for i, ref := range wordRefs {
		var word db.Audio
		word.BookId = file.BookId
		word.ChapterNum = file.Chapter
		word.AudioFile = file.Filename
		word.ScriptId = ref.scriptId
		word.WordId = ref.wordId // because hypenated words were split, multiple words can have the same wordId
		word.WordSeq = ref.wordSeq
		word.Text = ref.word
		word.Uroman = ref.uroman
		faWd := faWords[i]
		if len(faWd) > 0 {
			word.BeginTS = faWd[0].Start
			word.EndTS = faWd[len(faWd)-1].End
		}
		uromanChars := []rune(ref.uroman)
		var scores []float64
		for j, ch := range faWd {
			//word.FAScore += ch.Score
			scores = append(scores, ch.Score)
			faWd[j].Seq = j
			if faWd[j].Uroman != uromanChars[j] {
				log.ErrorNoErr(m.ctx, 500, "Norm", ref.uroman, "does not match")
			}
		}
		if len(faWd) > 0 {
			//word.FAScore = word.FAScore / float64(len(faWd))
			// Geometric mean of the char scores, so that one confident char cannot hide
			// several badly aligned ones, as an arithmetic mean does.
			word.FAScore = fa.GeometricMean(scores)
		}
		word.Chars = faWd
		words = append(words, word)
	}
	m.fillEmptyWords(words)
	var wordsByLine [][]db.Audio
	wordsByLine = m.groupByLine(words)
	var verses []db.Audio
	verses = m.summarizeByVerse(wordsByLine)
	verses = m.padVerses(verses)
	duration, status := ffmpeg.GetAudioDuration(m.ctx, file.Directory, file.Filename)
	if status != nil {
		return status
	}
	last := len(verses) - 1
	verses[last].EndTS = min(verses[last].EndTS, duration)
	verses[last].PlayEndTS = duration
	status = m.conn.UpdateScriptFATimestamps(verses)
	if status != nil {
		return status
	}
	status = m.conn.UpdateWordFATimestamps(words)
	if status != nil {
		return status
	}
	status = m.conn.InsertAudioChars(words)
	return status
}

func (m *MMSAlign) groupByLine(words []db.Audio) [][]db.Audio {
	var result [][]db.Audio
	if len(words) == 0 {
		return result
	}
	currWd := words[0].ScriptId
	start := 0
	for i, wd := range words {
		if wd.ScriptId != currWd {
			currWd = wd.ScriptId
			oneLine := make([]db.Audio, i-start)
			copy(oneLine, words[start:i])
			result = append(result, oneLine)
			start = i
		}
	}
	if start != len(words) {
		lastLine := make([]db.Audio, len(words)-start)
		copy(lastLine, words[start:])
		result = append(result, lastLine)
	}
	return result
}

func (m *MMSAlign) summarizeByVerse(chapter [][]db.Audio) []db.Audio {
	var result []db.Audio
	for _, verse := range chapter {
		var vs = verse[0]
		vs.EndTS = verse[len(verse)-1].EndTS
		// A word with no FA chars has a zero-length time at the previous word's end, which can be
		// in the previous verse, so the verse's speech is bounded by its aligned words when it has any.
		aligned := false
		for _, word := range verse {
			if len(word.Chars) == 0 {
				continue
			}
			if !aligned {
				vs.BeginTS = word.BeginTS
				aligned = true
			}
			vs.EndTS = word.EndTS
		}
		var text []string
		var uroman []string
		var scores []float64
		for _, word := range verse {
			text = append(text, word.Text)
			uroman = append(uroman, word.Uroman)
			scores = append(scores, word.FAScore)
		}
		vs.Text = strings.Join(text, " ")
		vs.Uroman = strings.Join(uroman, " ")
		//vs.FAScore = m.average(scores, 5)
		vs.FAScore = fa.GeometricMean(scores)
		result = append(result, vs)
	}
	return result
}

//func (m *MMSAlign) average(scores []float64, precision int) float64 {
//	var sum float64
//	for _, scr := range scores {
//		sum += scr
//	}
//	avg := sum / float64(len(scores))
//	pow := math.Pow10(precision)
//	result := math.Round(avg*pow) / pow
//	return result
//}

// padVerses adds generic.AudioPadSec before the first word and after the last word of each verse
// of one audio file, limited to half the gap to the neighbouring verse.  Phrase samples are
// padded by the same rule, so that training on phrases and ASR of verses hear the same context.
// It also sets the play times used by the reports, which leave no audio out: each verse plays
// from the midpoint of the gap before it to the midpoint of the gap after it, the first verse
// from 0, and the last verse to the end of the file, which the caller sets.
func (m *MMSAlign) padVerses(parts []db.Audio) []db.Audio {
	return PadVerses(parts)
}

// PadVerses sets the padded times and the play times of the verses of one audio file, as
// mms_align does (see Verse times in the package comment). chapter_align uses it, so that its
// verses are padded by the same rule.
func PadVerses(parts []db.Audio) []db.Audio {
	speech := make([]db.Audio, len(parts))
	copy(speech, parts)
	for i := range parts {
		var prevEnd, nextBegin float64
		if i > 0 {
			prevEnd = speech[i-1].EndTS
		}
		if i+1 < len(parts) {
			nextBegin = speech[i+1].BeginTS
		}
		parts[i].BeginTS = generic.PadBegin(speech[i].BeginTS, prevEnd, i > 0)
		parts[i].EndTS = generic.PadEnd(speech[i].EndTS, nextBegin, i+1 < len(parts))
		parts[i].PlayBeginTS = 0.0
		if i > 0 {
			parts[i].PlayBeginTS = (prevEnd + speech[i].BeginTS) / 2
		}
		parts[i].PlayEndTS = parts[i].EndTS
		if i+1 < len(parts) {
			parts[i].PlayEndTS = (speech[i].EndTS + nextBegin) / 2
		}
	}
	return parts
}

// fillEmptyWords gives each word that received no characters from forced alignment
// (e.g. a footnote reference like "12:13", which uroman reduces to nothing) a
// zero-length timestamp at the end of the previous word, so verse rollups and
// padVerses never see the default 0 timestamps.
func (m *MMSAlign) fillEmptyWords(words []db.Audio) {
	for i := range words {
		if len(words[i].Chars) > 0 {
			continue
		}
		var ts float64
		if i > 0 {
			ts = words[i-1].EndTS
		} else {
			// No previous word: use the start of the first word that has characters
			for j := 1; j < len(words); j++ {
				if len(words[j].Chars) > 0 {
					ts = words[j].BeginTS
					break
				}
			}
		}
		words[i].BeginTS = ts
		words[i].EndTS = ts
		log.Warn(m.ctx, "No FA chars for word", words[i].Text, "in script", words[i].ScriptId, "- using", ts)
	}
}
