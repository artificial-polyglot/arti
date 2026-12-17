package validation

import (
	"context"
	"database/sql"
	"encoding/csv"
	"strings"

	"github.com/artificial-polyglot/arti/cmd/output/proofing_rpt"
	"github.com/artificial-polyglot/arti/cmd/speech_to_text/filters"
	"github.com/artificial-polyglot/arti/db"
	"github.com/artificial-polyglot/arti/generic"
	"github.com/artificial-polyglot/arti/input/precheck"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
	"github.com/artificial-polyglot/arti/utility/diff"
	"github.com/artificial-polyglot/arti/utility/s3_datastore"
)

const compareRptCutoff = 2

type pruneSource int

const (
	notPruned pruneSource = iota
	faScore
	silence
	both
)

func (p pruneSource) String() string {
	switch p {
	case notPruned:
		return "Not Pruned"
	case faScore:
		return "FAScore Pruned"
	case silence:
		return "Silence Pruned"
	case both:
		return "Both Pruned"
	default:
		return "unknown"
	}
}

// Process writes the validation report for the run's database and returns it. See the package
// comment for what the report shows.
func Process(database db.DBAdapter, req request.Request) ([]db.Output, *log.Status) {
	ctx := database.Ctx
	var output []db.Output
	verses, status := selectVerses(database)
	if status != nil {
		return output, status
	}
	// The STT filters run here as they do in compare_rpt, so the report shows what they do to
	// the CER, and whether any of them removed a known error.
	var filtered []generic.Verse2
	var filterRes filters.Results
	if filters.AnyOn(req.STTFilters) {
		filtered, filterRes, status = filters.RunFilters(database, verses, req.STTFilters)
		if status != nil {
			return output, status
		}
	}
	phraseMode, status := usesPhrasePruning(database)
	if status != nil {
		return output, status
	}
	var prunedMap map[int64]prunedVerse
	var phrases phraseData
	if phraseMode {
		phrases, status = selectPhraseData(database)
	} else {
		prunedMap, status = selectPrunedData(database)
	}
	if status != nil {
		return output, status
	}
	computeCER := func(vss []generic.Verse2) cerResult {
		var r cerResult
		if phraseMode {
			r.charCnt, r.sampleCnt, r.validation = computePhraseLevenshtein(vss, phrases)
		} else {
			r.charCnt, r.sampleCnt = computeCharLevenshtein(vss, prunedMap)
			r.validation = computeValidationSet(vss, prunedMap)
		}
		return r
	}
	before := computeCER(verses)
	var after *cerResult
	if filtered != nil {
		r := computeCER(filtered)
		after = &r
	}
	knownErrorList, status1 := readAudioErrorData(ctx, req.DatasetName, req.AudioData.AWSS3)
	if status1 != nil {
		return output, status1
	}
	var knownErrors []knownError
	if len(knownErrorList) > 0 {
		faRankMap, status3 := selectVerseFARank(database)
		if status3 != nil {
			return output, status3
		}
		knownErrors = checkKnownErrors(verses, prunedMap, faRankMap, knownErrorList)
		if filtered != nil {
			knownErrors = checkFilteredKnownErrors(knownErrors, filtered, prunedMap, faRankMap, knownErrorList, filterRes)
		}
		if phraseMode {
			addPhraseStatus(knownErrors, phrases)
		}
	}
	unit := "Verses"
	if phraseMode {
		unit = "Phrases"
	}
	rptPath, status2 := generateReport(ctx, req.DatasetName, unit, before, after, filterRes.StageNames(), knownErrors,
		readTrainingTable(ctx, req))
	if status2 != nil {
		return output, status2
	}
	var out = db.Output{Component: "validate_rpt", Report: "validation_report", FilePath: rptPath}
	output = append(output, out)
	return output, nil
}

// cerResult is the char error counts by prune status, and of the validation set.
type cerResult struct {
	charCnt    map[pruneSource]diff.Counts
	sampleCnt  map[pruneSource]int
	validation validationSet
}

// checkFilteredKnownErrors checks the known errors again after the STT filters.  The result
// is what the filters leave, with what was found before the filters kept beside it.  An error
// that was caught before the filters, but is not caught after, records the filter that removed it.
func checkFilteredKnownErrors(beforeErrs []knownError, filtered []generic.Verse2, prune map[int64]prunedVerse,
	faRanks map[int64]faRank, errors []audioError, res filters.Results) []knownError {
	result := checkKnownErrors(filtered, prune, faRanks, errors)
	for i := range result {
		bf := beforeErrs[i]
		result[i].filtered = true
		result[i].beforeLargest = bf.largestDiff
		result[i].beforeDiffs = bf.diffs
		if !result[i].found || bf.largestDiff <= compareRptCutoff || result[i].largestDiff > compareRptCutoff {
			continue
		}
		stages := res.VerseStages(result[i].scriptId)
		for _, st := range stages[min(1, len(stages)):] {
			if _, largest, _ := verseDiff(st.Verse); largest <= compareRptCutoff {
				result[i].removedBy = st.Name
				break
			}
		}
	}
	return result
}

type prunedVerse struct {
	scriptId   int64
	reason     pruneSource
	minFAScore float64
	reference  generic.VerseRef
}

// faRank is a verse's minimum words.fa_score, which mms_align stores as the
// geometric mean of each word's char fa_scores, and its percentile among all
// verses ranked the same way VerseDataPruner ranks them (lowest = 0).
type faRank struct {
	minFAScore sql.NullFloat64
	percentile float64
}

type knownError struct {
	reference   string
	scriptId    int64
	pruned      pruneSource
	status      string // when set, reported instead of pruned
	faRank      faRank
	faRankFound bool
	cer         diff.Counts
	largestDiff int
	found       bool
	diffs       []diff.Diff
	knownText   string // the script line text from _Audio_Errors.csv, with {=}/{-} markers
	// Set when the STT filters ran; the fields above are then after the filters.
	filtered      bool
	beforeLargest int
	beforeDiffs   []diff.Diff
	removedBy     string // the filter that took the error below the cutoff, if one did
}

func computeCharLevenshtein(verses []generic.Verse2, pruned map[int64]prunedVerse) (map[pruneSource]diff.Counts, map[pruneSource]int) {
	result := map[pruneSource]diff.Counts{notPruned: {}, faScore: {}, silence: {}, both: {}}
	verseCount := make(map[pruneSource]int)
	for _, vs := range verses {
		cnt := diff.Count(diff.CharLevenshtein(vs.Text(), vs.ASRText))
		reason := pruned[vs.ScriptId].reason // missing verse -> zero value, notPruned
		total := result[reason]
		total.Add(cnt)
		result[reason] = total
		verseCount[reason]++
	}
	return result, verseCount
}

// validationSet is the union of all pruned verses or phrases, whatever the prune source.
// These samples were excluded from training, so they are the validation dataset,
// and its CER is the single value used to compare models and training parameters.
type validationSet struct {
	count int
	cer   diff.Counts
}

func computeValidationSet(verses []generic.Verse2, pruned map[int64]prunedVerse) validationSet {
	var result validationSet
	for _, vs := range verses {
		if _, ok := pruned[vs.ScriptId]; !ok {
			continue
		}
		result.count++
		result.cer.Add(diff.Count(diff.CharLevenshtein(vs.Text(), vs.ASRText)))
	}
	return result
}

func checkKnownErrors(verses []generic.Verse2, prune map[int64]prunedVerse, faRanks map[int64]faRank, errors []audioError) []knownError {
	var result []knownError
	var refMap = make(map[generic.VerseRef]generic.Verse2)
	for _, vs := range verses {
		refMap[vs.LineRef] = vs
	}
	for _, er := range errors {
		var known knownError
		known.reference = er.reference
		known.knownText = er.text
		ref := generic.NewVerseRef(er.reference)
		vs, found := refMap[ref]
		known.found = found
		if found {
			known.scriptId = vs.ScriptId
			pruned, ok := prune[vs.ScriptId]
			if ok {
				known.pruned = pruned.reason
			} else {
				known.pruned = notPruned
			}
			known.faRank, known.faRankFound = faRanks[vs.ScriptId]
			known.cer, known.largestDiff, known.diffs = verseDiff(vs)
		}
		result = append(result, known)
	}
	return result
}

// verseDiff returns the char error counts of a verse's ASR, the length of its largest difference,
// and the diff itself.
func verseDiff(vs generic.Verse2) (diff.Counts, int, []diff.Diff) {
	cer := diff.Count(diff.CharLevenshtein(vs.Text(), vs.ASRText))
	diffs := diff.DiffConvert(vs.Text(), vs.ASRText)
	pair := vs.ToPair()
	pair.Text.Diffs = diffs
	return cer, pair.LargestLength(), diffs
}

// selectVerseFARank ranks verses exactly as cmd/training/wav2vec2 VerseDataPruner
// does (min word fa_score, ties by script_id, headings excluded), so a
// percentile at or below pctExcludePruneData means the verse was FA pruned.
func selectVerseFARank(database db.DBAdapter) (map[int64]faRank, *log.Status) {
	ctx := database.Ctx
	var result = make(map[int64]faRank)
	query := `WITH verse_min AS (
			SELECT s.script_id, MIN(w.fa_score) AS min_fa_score
			FROM scripts s JOIN words w ON w.script_id = s.script_id
			WHERE w.ttype = 'W' AND s.verse_str != '0'
			GROUP BY s.script_id
		)
		SELECT v.script_id, v.min_fa_score,
			ROW_NUMBER() OVER (ORDER BY v.min_fa_score, v.script_id) AS rank_num,
			COUNT(*) OVER () AS total
		FROM verse_min v`
	rows, err := database.DB.Query(query)
	if err != nil {
		return result, log.Error(ctx, 500, err, "Could not execute ", query)
	}
	defer rows.Close()
	for rows.Next() {
		var scriptId int64
		var rank faRank
		var rankNum int
		var total int
		err = rows.Scan(&scriptId, &rank.minFAScore, &rankNum, &total)
		if err != nil {
			return result, log.Error(ctx, 500, err, `Error scanning in SelectVerseFARank`)
		}
		rank.percentile = float64(rankNum) * 100.0 / float64(total)
		result[scriptId] = rank
	}
	err = rows.Err()
	if err != nil {
		return result, log.Error(ctx, 500, err, `Error at end of rows in SelectVerseFARank`)
	}
	return result, nil
}

// selectVerses is pulling in all kinds of not needed data from the qa_align tables.  The only
// data that is used by this module from this data is script_id, book_id, chapter_num, verse_str,
// text pulled from words table, and transcript from scripts_qa_align.
func selectVerses(database db.DBAdapter) ([]generic.Verse2, *log.Status) {
	verses, status := proofing_rpt.SelectCharData(database)
	if status != nil {
		return verses, status
	}
	status = proofing_rpt.AddASRTranscript(database, verses)
	if status != nil {
		return verses, status
	}
	return verses, nil
}

// audioError is one row of {dataset}_Audio_Errors.csv: a reference ("MAT 2:3"), the
// script line number, and the script line text with {=} before text that was
// recorded and {-} before text the recording team found missing from the audio.
type audioError struct {
	reference string
	lineNo    string
	text      string
}

func readAudioErrorData(ctx context.Context, datasetName string, s3AudioPath string) ([]audioError, *log.Status) {
	var result []audioError
	const scheme = "s3://"
	parts := strings.SplitN(strings.TrimPrefix(s3AudioPath, scheme), "/", 3)
	if !strings.HasPrefix(s3AudioPath, scheme) || len(parts) < 2 {
		return result, nil // Audio is not in S3 (e.g. Bible Brain), so there is no errors file
	}
	bucket := parts[0]
	objKey := parts[1] + "/" + datasetName + "_Audio_Errors.csv"
	s3, status := s3_datastore.NewS3Client(ctx)
	if status != nil {
		return result, status
	}
	exists, status := s3.ObjectExists(bucket, objKey)
	if status != nil {
		return result, status
	}
	if !exists {
		return result, nil // No _Audio_Errors.csv file is OK.
	}
	bytes, status := s3.GetObject(bucket, objKey)
	if status != nil {
		return result, status
	}
	content := strings.TrimPrefix(string(bytes), "\uFEFF")
	reader := csv.NewReader(strings.NewReader(content))
	reader.FieldsPerRecord = 3
	records, err := reader.ReadAll()
	if err != nil {
		return result, log.Error(ctx, 500, err, "Could not parse", objKey)
	}
	for _, rec := range records {
		reference := strings.TrimSpace(rec[0])
		bookId, rest, _ := strings.Cut(reference, " ")
		corrected := precheck.IsBookId(bookId) // e.g. recording teams use JMS, the database uses JAS
		if corrected == "" {
			return result, log.ErrorNoErr(ctx, 500, "Invalid book id", bookId, "in", objKey, "reference", reference)
		}
		reference = corrected + " " + rest
		result = append(result, audioError{reference: reference, lineNo: strings.TrimSpace(rec[1]), text: rec[2]})
	}
	return result, nil
}

func selectPrunedData(database db.DBAdapter) (map[int64]prunedVerse, *log.Status) {
	ctx := database.Ctx
	var result = make(map[int64]prunedVerse)
	union, status := prunedUnion(database,
		`SELECT script_id, 1 AS reason, COALESCE(min_fa_score, 0) AS min_fa_score FROM pruned_data`,
		`SELECT script_id, 2 AS reason, 0 AS min_fa_score FROM pruned_silence`)
	if status != nil || union == "" {
		return result, status
	}
	query := `SELECT u.script_id, s.book_id, s.chapter_num, s.verse_str, u.reason, u.min_fa_score
		FROM (` + union + `) u
		JOIN scripts s ON s.script_id = u.script_id
		ORDER BY u.script_id, u.reason`
	rows, err := database.DB.Query(query)
	if err != nil {
		return result, log.Error(ctx, 500, err, "Could not execute ", query)
	}
	defer rows.Close()
	for rows.Next() {
		var p prunedVerse
		var bookId string
		var chapterNum int
		var verseStr string
		err = rows.Scan(&p.scriptId, &bookId, &chapterNum, &verseStr, &p.reason, &p.minFAScore)
		if err != nil {
			return result, log.Error(ctx, 500, err, `Error scanning in SelectPrunedData`)
		}
		p.reference = generic.VerseRef{BookId: bookId, ChapterNum: chapterNum, VerseStr: verseStr}
		exists, found := result[p.scriptId]
		if found {
			exists.reason = both
			result[p.scriptId] = exists
		} else {
			result[p.scriptId] = p
		}
	}
	err = rows.Err()
	if err != nil {
		return result, log.Error(ctx, 500, err, `Error at end of rows in SelectPrunedData`)
	}
	return result, nil
}

// prunedUnion joins with UNION ALL the selects from pruned_data and pruned_silence (in that order)
// whose table exists.  Training creates them, so a run that did not train, e.g. one using an
// existing model on a new database, has neither and returns "": nothing was pruned.
func prunedUnion(database db.DBAdapter, fromPrunedData string, fromPrunedSilence string) (string, *log.Status) {
	var parts []string
	for _, p := range []struct{ table, query string }{{"pruned_data", fromPrunedData}, {"pruned_silence", fromPrunedSilence}} {
		var count int
		query := `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`
		err := database.DB.QueryRow(query, p.table).Scan(&count)
		if err != nil {
			return "", log.Error(database.Ctx, 500, err, query)
		}
		if count > 0 {
			parts = append(parts, p.query)
		}
	}
	return strings.Join(parts, " UNION ALL "), nil
}
