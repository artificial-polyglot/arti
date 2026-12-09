package validate

import (
	"strings"

	"github.com/artificial-polyglot/arti/request"
)

func (r *RequestValidator) Depend(req request.Request) {
	if req.Database.AWSS3 != "" {
		if req.IsNew {
			r.add(`When database.aws_s3 is set, is_new must be false`)
		}
	}
	if !req.Timestamps.NoTimestamps {
		if req.AudioData.NoAudio {
			r.add(`Timestamps are requested, but there is no audio`)
		}
		if req.TextData.NoText && !req.Timestamps.BibleBrain {
			r.add(`Timestamps are requested, but there is no text`)
		}
	}
	if req.Timestamps.MMSFAVerse || req.Timestamps.MMSAlign || req.Timestamps.ChapterAlign {
		if req.TextData.NoText {
			r.add(`Timestamp estimation requested, but there is no text data`)
		}
	}
	// chapter_align aligns with a model that training2 has already trained.  Timestamps come
	// before training in a run, and chapter_align writes no word timestamps to train on.
	if req.Timestamps.ChapterAlign {
		if req.Training2.ModelBase == `` {
			r.add(`timestamps chapter_align requires training2 model_base, the trained model it aligns with`)
		}
		if req.Training2.RedoTraining {
			r.add(`timestamps chapter_align cannot be used with training2 redo_training; it uses an existing model`)
		}
	}
	if !req.SpeechToText.NoSpeechToText {
		if req.AudioData.NoAudio {
			r.add(`Speech to Text is requested, but there is no audio`)
		}
	}
	// The proofing and compare reports read the qa_align tables.  They come either from qa_align
	// in this run, or from an existing database that already has qa_align results.  Any other
	// speech_to_text runs on an *_audio copy of the database, which has no qa_align tables.
	reports := reportNames(req.Output)
	if reports != `` {
		if !req.SpeechToText.NoSpeechToText && !req.SpeechToText.QAAlign {
			r.add(reports + ` requested, but speech_to_text is not qa_align`)
		} else if req.SpeechToText.NoSpeechToText && req.IsNew {
			r.add(reports + ` requested, but there is no speech_to_text qa_align and no existing dataset`)
		}
	}
	if req.Compare.HTMLReport && req.SpeechToText.QAAlign {
		r.add(`compare html_report cannot be used with speech_to_text qa_align; use output compare_report`)
	}
	//	if req.AudioProof.HTMLReport {
	//		if req.IsNew {
	//			if !req.Timestamps.MMSAlign {
	//				r.errors = append(r.errors, `AudioProof is requested, but there is no mms_align`)
	//			}
	//if !req.SpeechToText.MMS {
	//	r.errors = append(r.errors, `AudioProof is requested, but there is no MMS_ASR`)
	//}
	//		} //else {
	//	if req.AudioProof.BaseDataset == "" {
	//		r.errors = append(r.errors, `AudioProof is requested on existing dataset, but there is no BaseDataset`)
	//	}
	//}
	//	}
}

// reportNames lists the requested output reports that need qa_align results.
func reportNames(o request.Output) string {
	var names []string
	if o.ProofingReport {
		names = append(names, `output proofing_report`)
	}
	if o.CompareReport {
		names = append(names, `output compare_report`)
	}
	return strings.Join(names, ` and `)
}
