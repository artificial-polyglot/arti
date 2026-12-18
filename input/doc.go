// Package input finds the text and audio files that a request names, and the databases of earlier
// runs, and brings them to the machine the job runs on.
//
// The controller calls it for the text, then for the audio. Where the files come from depends on
// the request's text_data or audio_data:
//
//   - aws_s3: [AWSS3Input] lists the files in a bucket folder that match a glob, such as
//     s3://Input/MyFolder/audio/*.mp3, and downloads them to FCBH_DATASET_FILES.
//   - file: [FileInput] finds the files on the local disk that match a glob.
//   - bible_brain: [DBPDirectory] finds the files that package fetch has already downloaded from
//     Bible Brain into FCBH_DATASET_FILES/{bible_id}/{fileset}.
//
// Each returns a list of [generic.InputFile], which package precheck then checks. A module that
// needs a file later, such as qa_align with its chapter audio, gets it again with [Download].
//
// The database of an earlier run is downloaded by [DownloadDatabaseFile], and the database of the
// base dataset of a comparison by [DownloadToDBLocation].
//
// # File names
//
// Arti learns the book, chapter and testament of each file from its name. The naming rules for
// USFM, USX, scripts and the audio files (Bible Brain versions 2 and 4, and VOX script audio) are
// in this folder's README.
package input
