// Package wav2vec2 trains a speech to text model for a dataset, from the dataset's own audio and
// text.
//
// The languages Arti proofs have usually just been translated, so almost none of them are among
// the languages that any existing speech model was trained on. Arti therefore trains a model for
// each dataset. The pretrained model is a starting point that already knows how to hear speech.
// Training teaches it the sounds and spelling of the new language. qa_align then uses the model to
// transcribe the dataset (see package qa_align).
//
// A request trains with its training2 section. The values in the request templates are the result
// of extensive testing:
//
//	training2:
//	  model_base: facebook/mms-1b
//	  sample_type: phrase
//	  fa_prune_pct: 5.5
//	  batch_mb: 4
//	  num_epochs: 32
//	  learning_rate: 7E-05
//	  warmup_pct: 5
//	  grad_norm_max: 0.4
//
// The controller uses [Wav2Vec2Trainer]. A dataset that already has a model is not trained again
// ([Wav2Vec2Trainer.HasModel]), unless redo_training is set. After [Wav2Vec2Trainer.Train], the
// controller checks that a new model was written ([Wav2Vec2Trainer.VerifyTrained]), and saves it to
// the Models bucket under its model base and dataset name.
//
// # The model
//
// The model is a wav2vec2 model with a CTC output layer, whose vocabulary is the characters of the
// dataset's text. model_base chooses the starting point:
//
//   - A pretrained encoder, such as facebook/mms-1b (the default) or facebook/mms-300m. The whole
//     model is trained, except the convolutional layers that read the raw audio.
//   - facebook/mms-1b-all with an MMS adapter. The base model is frozen, and only a small added
//     set of weights, the adapter, is trained.
//   - wav2vec2ctc: a model trained from nothing, to see how much pretraining helps.
//
// About a dozen base models were tested and compared, and only a few gave excellent results.
//
// # Samples
//
// sample_type chooses what each training sample is: a verse, a phrase (the words between
// punctuation marks), or a word. Samples are cut from the audio at their forced alignment times
// (see package mms_align). Phrases of a single word are joined to a neighbouring phrase, and each
// phrase is padded with a little of the audio around it, as verses are.
//
// # Keeping errors out of training
//
// A model trained on a recording that contains mistakes would learn the mistakes, and would no
// longer report them. So before training, the Go code removes the samples most likely to contain
// an error, and records them in the pruned_data and pruned_silence tables:
//
//   - The samples whose weakest word has the lowest forced alignment score. fa_prune_pct sets the
//     percentage removed. A percentage is used rather than a fixed score, because scores vary
//     widely from one language to another.
//   - The 400 samples with the longest pauses between words, which often mark a word that was
//     skipped or a passage that was reread. For word samples, the words whose duration per
//     character is far above the mean.
//   - Headings, which are often not read.
//
// # Training and choosing the epoch
//
// Training itself is done by trainer.py and the Python files beside it, which Train runs. The
// removed samples become the validation set. After each epoch they are transcribed and their
// character error rate (CER) is measured, along with up to 500 verses used in training,
// transcribed as qa_align will transcribe them. Training runs for num_epochs. The learning rate
// rises during a warmup of warmup_pct, then falls linearly to zero at the last epoch. The model is
// saved after each epoch. (early_stop.py can also stop training once the CER stops improving, but
// that is turned off for now.)
//
// The epoch published is the one with the lowest CER on the trained verses, cut at their phrases
// with the gaps included, or for verse samples transcribed whole, because that is how qa_align
// uses the model. If the model is still producing mostly empty transcripts after 4000 updates,
// training fails instead of publishing a useless model. Each epoch's loss and validation
// CER are saved in training_info.json beside the model, and are shown in the validation report
// (see package validation).
//
// # Environment
//
//   - FCBH_MODELS_BUCKET: the bucket that holds the models
//   - FCBH_MMS_ADAPTER_PYTHON: the Python that runs trainer.py
//   - FCBH_DATASET_TMP: where each epoch's model is kept during training
//   - GOPROJ: the root of the repository, where trainer.py is found
package wav2vec2
