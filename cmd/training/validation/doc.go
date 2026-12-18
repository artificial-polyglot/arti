// Package validation writes the validation report, which measures how well the trained model
// transcribes the dataset, and whether the samples kept out of training were the ones with
// errors.
//
// It needs no setting of its own: the controller calls [Process] after speech to text whenever
// the request runs qa_align, because the report reads qa_align's results.
//
// # Background
//
// Before training, Arti removes the samples most likely to contain a reading error, so that the
// model does not learn the errors (see package wav2vec2). A sample is removed when its weakest word
// has one of the lowest forced alignment scores (FA score pruning), or when it has one of the
// longest pauses between words (silence pruning). The removed samples are not wasted: they are
// the validation set.
//
// # The character error rate
//
// The report compares each verse's text with its qa_align transcript, using a Levenshtein
// alignment, and gives the character error rate (CER) by how the sample was treated in training:
// not pruned, FA score pruned, silence pruned, or both. When pruning has worked, the pruned
// samples have a higher CER than those trained on. The CER of the whole validation set is the
// single number used to compare models and training settings.
//
// When training cut the samples at phrases (sample_type phrase), the counts are by phrase. The
// transcript is still of the whole verse, so each error is counted in the phrase where it occurs,
// and the validation set is only the pruned phrases.
//
// When the request's stt_filters are on, they run here as they do in the compare report (see
// package filters), and the report gives the CER both before and after them.
//
// # Known errors
//
// For some test datasets, the recording team has listed the reading errors that they found, in a
// file {dataset}_Audio_Errors.csv beside the audio in the input bucket. When the file is present,
// the report checks each known error: whether training pruned its verse, the verse's FA score and
// its rank among all verses, and whether its largest difference is long enough to be listed in
// the compare report. When filters ran, it also records any known error that a filter removed.
// The file exists only for test datasets. A dataset without one gets a report without this
// section.
//
// # Training
//
// When the model's training_info.json is present, the report also lists each epoch of training:
// its loss, the CER of each validation group, and which epoch was published.
//
// # Output
//
// Process writes {dataset}_Validation.html to FCBH_DATASET_TMP and returns it. The database is not
// changed.
package validation
