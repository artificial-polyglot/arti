package validation

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"

	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
	"github.com/artificial-polyglot/arti/utility/model_store"
)

// trainingInfo is the part of the trainer's training_info.json that the report shows.  It is in
// the local model directory both after training and after qa_align downloads the latest model.
type trainingInfo struct {
	PublishedEpoch *int            `json:"published_epoch"`
	EpochsRun      int             `json:"epochs_run"`
	StopReason     string          `json:"stop_reason"`
	Epochs         []trainingEpoch `json:"epochs"`
}

type trainingEpoch struct {
	Epoch      int                        `json:"epoch"`
	Loss       float64                    `json:"loss"`
	Validation map[string]validationGroup `json:"validation"`
}

type validationGroup struct {
	CER        *float64 `json:"cer"`
	NumSamples int      `json:"num_samples"`
}

// epochRow is one epoch of the training table in the report.
type epochRow struct {
	Epoch     int
	Loss      string
	FAScore   string
	Silence   string
	All       string
	Verse     string
	VersePhr  string // the same verses transcribed phrase by phrase, the transcripts joined
	VerseGaps string // the same verses cut at phrases with the gaps between them included
	Published bool
}

// trainingTable is the training section of the report.
type trainingTable struct {
	Rows       []epochRow
	HasVerse   bool // the "verse" group of trained verses was validated
	HasPhrases bool // the trained verses were also transcribed phrase by phrase
	HasGaps    bool // the trained verses were also transcribed in pieces that include the gaps
	VerseCount int
	StopReason string
}

// readTrainingTable reads training_info.json of the model in the request.  It returns nil when
// there is no model or file, or the file has no validation, since the report is still useful
// without it.
func readTrainingTable(ctx context.Context, req request.Request) *trainingTable {
	if req.Training2.ModelBase == "" {
		return nil
	}
	dir := model_store.LocalDir(req.Training2.ModelBase, req.DatasetName, req.LanguageISO)
	path := filepath.Join(dir, "training_info.json")
	content, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Warn(ctx, err, "Could not read", path)
		}
		return nil
	}
	var info trainingInfo
	err = json.Unmarshal(content, &info)
	if err != nil {
		log.Warn(ctx, err, "Could not parse", path)
		return nil
	}
	return buildTrainingTable(info)
}

func buildTrainingTable(info trainingInfo) *trainingTable {
	table := trainingTable{StopReason: info.StopReason}
	cer := func(v map[string]validationGroup, group string) string {
		g, ok := v[group]
		if !ok || g.CER == nil || g.NumSamples == 0 {
			return ""
		}
		return strconv.FormatFloat(*g.CER, 'f', 4, 64)
	}
	for _, ep := range info.Epochs {
		if ep.Validation == nil {
			continue
		}
		row := epochRow{
			Epoch:     ep.Epoch,
			Loss:      strconv.FormatFloat(ep.Loss, 'f', 4, 64),
			FAScore:   cer(ep.Validation, "fa_score"),
			Silence:   cer(ep.Validation, "silence"),
			All:       cer(ep.Validation, "all"),
			Verse:     cer(ep.Validation, "verse"),
			VersePhr:  cer(ep.Validation, "verse_phrases"),
			VerseGaps: cer(ep.Validation, "verse_gaps"),
			Published: info.PublishedEpoch != nil && *info.PublishedEpoch == ep.Epoch,
		}
		if row.Verse != "" {
			table.HasVerse = true
			table.VerseCount = ep.Validation["verse"].NumSamples
		}
		if row.VersePhr != "" {
			table.HasPhrases = true
		}
		if row.VerseGaps != "" {
			table.HasGaps = true
		}
		table.Rows = append(table.Rows, row)
	}
	if len(table.Rows) == 0 {
		return nil
	}
	return &table
}
