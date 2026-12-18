package fetch

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/artificial-polyglot/arti/db"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
)

// APIDBPTimestamps gets the verse timestamps of an audio fileset from Bible Brain.
type APIDBPTimestamps struct {
	ctx     context.Context
	conn    db.DBAdapter
	audioId string
}

// NewAPIDBPTimestamps returns an APIDBPTimestamps for the audio fileset audioId.
func NewAPIDBPTimestamps(conn db.DBAdapter, audioId string) APIDBPTimestamps {
	var a APIDBPTimestamps
	a.ctx = conn.Ctx
	a.conn = conn
	a.audioId = audioId
	return a
}

// LoadTimestamps stores the timestamps of each chapter of testament as the begin and end times of
// its verses in the scripts table. It is an error if Bible Brain has no timestamps for the
// fileset.
func (a *APIDBPTimestamps) LoadTimestamps(testament request.Testament) (bool, *log.Status) {
	var result bool
	var status *log.Status
	var audioIdMap map[string]bool
	audioIdMap, status = a.HavingTimestamps()
	if status != nil {
		return false, status
	}
	coreId := strings.Split(a.audioId, "-")[0]
	_, ok := audioIdMap[coreId]
	if !ok {
		status = log.ErrorNoErr(a.ctx, 400, `There are no timestamps available`)
		return false, status
	}
	scripts, status := a.conn.SelectScriptIds()
	if status != nil {
		return false, status
	}
	if len(scripts) == 0 {
		status = log.ErrorNoErr(a.ctx, 400, `There is no script text in dataset for`, a.audioId)
		return false, status
	}
	var scriptMap = make(map[string]int)
	for _, scp := range scripts {
		key := scp.BookId + ` ` + strconv.Itoa(scp.ChapterNum) + `:` + scp.VerseStr
		scriptMap[key] = scp.ScriptId
	}
	lastBookId := ``
	lastChapter := -1
	for _, scp := range scripts {
		if scp.BookId != lastBookId || scp.ChapterNum != lastChapter {
			lastBookId = scp.BookId
			lastChapter = scp.ChapterNum
			if testament.HasNT(scp.BookId) || testament.HasOT(scp.BookId) {
				//fmt.Println("Getting Timestamps", scp.BookId, scp.ChapterNum)
				timestamp, status := a.Timestamps(scp.BookId, scp.ChapterNum)
				if status != nil {
					return false, status
				}
				var dbTimestamps []db.Timestamp
				var priorTS db.Timestamp
				for _, ts := range timestamp {
					var dbTS db.Timestamp
					dbTS.Id, ok = scriptMap[ts.Key()]
					if !ok {
						log.Warn(a.ctx, `Missing book, chapter, verse`, ts.Key())
					}
					dbTS.BeginTS = ts.Timestamp
					priorTS.EndTS = ts.Timestamp
					if priorTS.Id != 0 {
						dbTimestamps = append(dbTimestamps, priorTS)
					}
					priorTS = dbTS
				}
				dbTimestamps = append(dbTimestamps, priorTS)
				a.conn.UpdateScriptTimestamps(dbTimestamps)
				result = true
			}
		}
	}
	return result, status
}

// HavingTimestamps returns the ids of the filesets that Bible Brain has timestamps for.
func (a *APIDBPTimestamps) HavingTimestamps() (map[string]bool, *log.Status) {
	var result = make(map[string]bool)
	var status *log.Status
	var get = `https://4.dbt.io/api/timestamps?v=4`
	body, status := httpGet(a.ctx, get, false, `timestamps`)
	if status != nil {
		return result, status
	}
	var response []map[string]string
	err := json.Unmarshal(body, &response)
	if err != nil {
		status := log.Error(a.ctx, 500, err, "Error decoding DBP API /timestamp JSON")
		return result, status
	}
	for _, item := range response {
		for _, filesetId := range item {
			result[filesetId] = true
		}
	}
	return result, status
}

// Timestamp is the start time of one verse.
type Timestamp struct {
	BookId        string  `json:"book"`
	Chapter       string  `json:"chapter"`
	VerseStart    string  `json:"verse_start"`
	VerseStartAlt string  `json:"verse_start_alt"`
	Timestamp     float64 `json:"timestamp"`
}

// Key returns the verse's reference, such as "MAT 5:3".
func (t *Timestamp) Key() string {
	return t.BookId + ` ` + t.Chapter + `:` + t.VerseStart
}

type timestampsResp struct {
	Data []Timestamp `json:"data"`
}

// Timestamps gets the verse start times of one chapter.
func (a *APIDBPTimestamps) Timestamps(bookId string, chapter int) ([]Timestamp, *log.Status) {
	var result []Timestamp
	var status *log.Status
	chapterStr := strconv.Itoa(chapter)
	coreId := strings.Split(a.audioId, "-")[0]
	var get = `https://4.dbt.io/api/timestamps/` + coreId + `/` + bookId + `/` + chapterStr + `?v=4`
	body, status := httpGet(a.ctx, get, false, `timestamps`)
	if status != nil {
		return result, status
	}
	//fmt.Println("BODY:", string(body))
	var response timestampsResp
	err := json.Unmarshal(body, &response)
	if err != nil {
		return result, log.Error(a.ctx, 500, err, "Error decoding DBP API /timestamp JSON")
	}
	result = response.Data
	return result, status
}
