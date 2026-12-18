// Package request defines the request: the YAML file that says what one Arti run does.
//
// A request names the dataset and its language, where its text and audio are, and which module
// runs at each step of the controller's sequence (see package controller). [Request] is the whole
// file, and each of its sections is a type of its own, such as [Timestamps], [Training2] or
// [STTFilters]. The sections and their choices are described for users in README_YAML.md, and the
// request templates show the settings normally used.
//
// This package holds only the types, so that code needing just the types does not pull in a YAML
// library. Package decode reads and writes a request as YAML or JSON, and package validate checks
// it and fills in its defaults. The same validation runs in the run web page, compiled to
// WebAssembly, so that a request is checked before its files are uploaded.
//
// # Bucket words
//
// A request does not name real buckets. An s3:// path begins with one of three words, Input,
// Output or Models, as in s3://Input/N2ATGMLT/audio/*.mp3. [ResolveBuckets] replaces each word
// with the bucket the job was given, from FCBH_DATASET_IN_BUCKET, FCBH_DATASET_IO_BUCKET and
// FCBH_MODELS_BUCKET. A real bucket name is refused, so a request can only reach the job's own
// buckets, and the same request runs for any customer.
//
// # The run section
//
// The run section ([Run]) records where and how the request was run. A template gives only its
// platform, which says where the run page submits the request, and the run Worker fills in the
// rest. Nothing in it changes what the run does.
package request
