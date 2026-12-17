package validate

import (
	"slices"
	"strconv"
	"strings"

	"github.com/artificial-polyglot/arti/books"
	"github.com/artificial-polyglot/arti/request"
)

func (r *requestValidator) Validate(req *request.Request) {
	r.checkRequired(req)
	r.checkOutput(&req.Output)
	r.checkTestament(&req.Testament)
	r.checkDetail(&req.Detail)
	r.checkDatabase(req)
	r.checkAudioData(&req.AudioData)
	r.checkTextData(&req.TextData)
	r.checkTimestamps(&req.Timestamps)
	r.checkTraining2(&req.Training2)
	r.checkUseModel(req)
	r.checkTraining(&req.Training)
	r.checkSpeechToText(&req.SpeechToText)
	r.checkSTTDecoder(&req.STTDecoder) // exoerimental
	r.checkSTTFilters(&req.STTFilters)
	r.checkCompareChoice(&req.Compare.CompareSettings.DoubleQuotes, "DoubleQuotes")
	r.checkCompareChoice(&req.Compare.CompareSettings.Apostrophe, "Apostrophe")
	r.checkCompareChoice(&req.Compare.CompareSettings.Hyphen, "Hyphen")
	r.checkDiacriticalMarks(&req.Compare.CompareSettings.DiacriticalMarks)
	r.checkRun(&req.Run)
}

// checkRun checks only run.platform, which a template gives to say where the run page submits the
// request.  The rest of the run section is information the run Worker writes, and nothing in it
// changes the run.
func (r *requestValidator) checkRun(run *request.Run) {
	if run.Platform != `` && !slices.Contains(request.RunPlatforms, run.Platform) {
		r.add(`run.platform must be one of ` + strings.Join(request.RunPlatforms, `, `) + `, not ` + run.Platform)
	}
}

// checkUseModel refuses a use_model that names another dataset in a request that trains: training
// writes and then uses the dataset's own model.  It runs after checkTraining2, which sets
// training2.no_training when num_epochs is 0.
func (r *requestValidator) checkUseModel(req *request.Request) {
	if req.UseModel == `` || req.UseModel == req.DatasetName {
		return
	}
	if !req.Training2.NoTraining {
		r.add("use_model " + req.UseModel + " names another dataset's model, but the request trains (training2.num_epochs), " +
			"and a run that trains uses its own model; remove use_model or the training")
	}
}

func (r *requestValidator) checkRequired(req *request.Request) {
	if req.DatasetName == `` {
		r.add(`Required field dataset_name is empty`)
	}
	if req.BibleId == `` && req.LanguageISO == `` {
		r.add(`Required field bible_id: or language_iso: is empty`)
	}
	if req.Username == `` {
		r.add(`Required field username: is empty`)
	}
	req.DatasetName = strings.Replace(req.DatasetName, ` `, `_`, -1)
	req.UseModel = strings.Replace(strings.TrimSpace(req.UseModel), ` `, `_`, -1)
	if req.Compare.BaseDataset != `` {
		req.Compare.BaseDataset = strings.Replace(req.Compare.BaseDataset, ` `, `_`, -1)
	}
}

func (r *requestValidator) checkOutput(req *request.Output) {
	// all reports can be true or false, there is nothing to check
}

func (r *requestValidator) checkTestament(req *request.Testament) {
	if !req.OT && !req.NT && len(req.NTBooks) == 0 && len(req.OTBooks) == 0 {
		req.OT = true
		req.NT = true
	}
	for _, b := range req.OTBooks {
		if !slices.Contains(books.BookOT, b) {
			r.add("OT Book Id " + b + " is not known.")
		}
	}
	for _, b := range req.NTBooks {
		if !slices.Contains(books.BookNT, b) {
			r.add("NT Book Id " + b + " is not known.")
		}
	}
}

func (r *requestValidator) checkDetail(req *request.Detail) {
	if !req.Lines && !req.Verses {
		req.Verses = true
	}
	req.Words = true
}

func (r *requestValidator) checkDatabase(req *request.Request) {
	if req.IsNew {
		if req.Database.File != `` || req.Database.AWSS3 != `` {
			r.add("When request IsNew, database must be blank.")
		}
	} else {
		if req.Database.File == `` && req.Database.AWSS3 == `` {
			r.add("When request IsNew=false, database must be filled in.")
		}
	}
	if req.Database.File != `` && req.Database.AWSS3 != `` {
		r.add("The can be only one database source and one file.")
	}
	// TBD validate file
	// TBD validate awss3
}

// checkAudioData Is checking that no more than one item is selected.
// if none are selected, it will set the default: NoAudio
func (r *requestValidator) checkAudioData(req *request.AudioData) {
	var count int
	if req.BibleBrain.MP3_64 {
		count += 1
	}
	if req.BibleBrain.MP3_16 {
		count += 1
	}
	if req.BibleBrain.OPUS {
		count += 1
	}
	if req.File != "" {
		count += 1
	}
	if req.AWSS3 != "" {
		count += 1
	}
	if req.POST != "" {
		count += 1
	}
	if count == 0 {
		req.NoAudio = true
	} else if count > 1 {
		r.add("Only 1 source field can be set on AudioData")
	}
	// TBD validate sources esp awss3
}

func (r *requestValidator) checkTextData(req *request.TextData) {
	var count int
	if req.BibleBrain.TextUSXEdit {
		count += 1
	}
	if req.BibleBrain.TextPlainEdit {
		count += 1
	}
	if req.BibleBrain.TextPlain {
		count += 1
	}
	if req.File != "" {
		count += 1
	}
	if req.AWSS3 != "" {
		count += 1
	}
	if req.POST != "" {
		count += 1
	}
	if count == 0 {
		req.NoText = true
	} else if count > 1 {
		r.add("Only 1 source field can be set on TextData")
	}
}

func (r *requestValidator) checkTimestamps(req *request.Timestamps) {
	var count int
	if req.BibleBrain {
		count += 1
	}
	if req.MMSFAVerse {
		count += 1
	}
	if req.MMSAlign {
		count += 1
	}
	if req.ChapterAlign {
		count += 1
	}
	if count == 0 {
		req.NoTimestamps = true
	} else if count > 1 {
		r.add("Only 1 source field can be set on Timestamps")
	}
}

func (r *requestValidator) checkTraining2(req *request.Training2) {
	if req.NumEpochs == 0 {
		req.NoTraining = true
	} else {
		if req.ModelBase == `` {
			r.add("model_base is required in Training2")
		}
		if req.SampleType == `` {
			r.add("sample_type is required in Training2")
		}
		if req.FAPrunePct == 0 {
			r.add("fa_prune_pct is required in Training2")
		}
		if req.BatchMB == 0 {
			r.add("batch_mb is required in Training2")
		}
		if req.LearningRate == 0.0 {
			r.add("learning_rate is required in Training2")
		}
		if req.WarmupPct == 0.0 {
			r.add("warmup_pct is required in Training2")
		} else if req.WarmupPct < 0.0 || req.WarmupPct > 100.0 {
			// The percent of num_epochs over which the learning rate rises from 0 (trainer.py).
			r.add("warmup_pct in Training2 must be more than 0 and at most 100, it is " + strconv.FormatFloat(req.WarmupPct, 'g', -1, 64))
		}
		if req.GradNormMax == 0.0 {
			r.add("grad_norm_max is required in Training2")
		}
		if req.MinAudioSec == 0.0 {
			r.add("min_audio_sec is required in Training2")
		}
		if req.LoggingSteps == 0 {
			r.add("logging_steps is required in Training2")
		}
		if req.GradAccum < 0 {
			r.add("grad_accum in Training2 cannot be negative")
		}
	}
}

func (r *requestValidator) checkTraining(req *request.Training) {
	if req.MMSAdapter.NumEpochs == 0 {
		req.NoTraining = true
	} else {
		if req.MMSAdapter.BatchMB == 0 {
			r.add("batch_mb is required in Training")
		}
		if req.MMSAdapter.LearningRate == 0 {
			r.add("learning_rate is required in Training")
		}
		if req.MMSAdapter.WarmupPct == 0 {
			r.add("warmup_pct is required in Training")
		}
		if req.MMSAdapter.GradNormMax == 0 {
			r.add("grad_norm_max is required in Training")
		}
	}
}

func (r *requestValidator) checkSpeechToText(req *request.SpeechToText) {
	var count int
	if req.MMS {
		count += 1
	}
	if req.MMSAdapter {
		count += 1
	}
	if req.QAAlign {
		count += 1
	}
	if count == 0 {
		req.NoSpeechToText = true
	} else if count > 1 {
		r.add("Only 1 source field can be set on SpeechToText")
	}
	if req.QAAlignPhrases && !req.QAAlign {
		r.add("speech_to_text qa_align_phrases requires qa_align")
	}
}

func (r *requestValidator) checkSTTDecoder(req *request.STTDecoder) {
	var count int
	if req.Greedy {
		count += 1
	}
	if req.Simple {
		count += 1
	}
	if req.Hotwords {
		count += 1
	}
	if req.Kenlm {
		count += 1
	}
	if count == 0 {
		req.NoSTTDecoder = true
	} else if count > 1 {
		r.add("Only source 1 field can be set on STTDecoder")
	}
}

func (r *requestValidator) checkSTTFilters(req *request.STTFilters) {
	// Each filter is just on and off, there is nothing to validate
}

func (r *requestValidator) checkCompareChoice(req *request.CompareChoice, fieldName string) {
	var count int
	if req.Remove {
		count += 1
	}
	if req.Normalize {
		count += 1
	}
	if count > 1 {
		r.errors = append(r.errors, "Only 1 field can be set on "+fieldName)
	}
}

func (r *requestValidator) checkDiacriticalMarks(req *request.DiacriticalChoice) {
	var count int
	if req.Remove {
		count += 1
	}
	if req.NormalizeNFC {
		count += 1
	}
	if req.NormalizeNFD {
		count += 1
	}
	if req.NormalizeNFKC {
		count += 1
	}
	if req.NormalizeNFKD {
		count += 1
	}
	if count > 1 {
		r.errors = append(r.errors, "Only 1 field can be set on DiacriticalMarks")
	}
}
