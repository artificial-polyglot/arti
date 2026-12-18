// Package validate checks a request (see package request) before a run starts, and fills in its
// defaults.
//
// [ValidateRequest] is called by the controller and by each standalone module. It returns one
// message for each problem found, or none. It checks:
//
//   - the required fields, such as dataset_name and username
//   - the s3:// paths, replacing the bucket words Input, Output and Models with the job's buckets
//     (see request.ResolveBuckets)
//   - each section on its own: that at most one choice is given where only one may be, and that
//     the values are allowed
//   - the sections against each other: for example, that timestamps have audio and text to align,
//     that chapter_align has a model, and that the compare and proofing reports have qa_align
//     results, from this run or from the database of an earlier one
//
// A section with no choice gets its "no" choice, such as audio_data no_audio or timestamps
// no_timestamps, and a training2 with no num_epochs gets no_training. The controller then skips
// those steps.
//
// # In the web page
//
// The same checks run in the run web page, compiled to WebAssembly (web-cloudflare/validate_wasm),
// before anything is uploaded. [ValidateAllWASM] checks the request, the names of the audio and
// text files, and the content of the text files, in one call. [ValidateRequestWASM] checks a
// request on its own, for a run on data already uploaded. In the page, the bucket words are
// checked but kept, since there is no job yet.
package validate
