// Package s3_datastore reads and writes Arti's buckets. It works with any storage that speaks the
// S3 protocol, such as Cloudflare R2 or Amazon S3.
//
// [NewS3Client] connects with four secrets (see package secret): S3_ENDPOINT_URL, S3_REGION,
// S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY. They are named apart from the AWS variables so that
// both can be set at once. For Amazon S3, S3_ENDPOINT_URL is left empty.
//
// # Reading
//
//   - [S3Client.DownloadFile] downloads one object in 64 MB pieces, so that a dropped connection
//     during a multi-gigabyte model download resumes where it stopped. It skips a file already
//     downloaded with the same content, and it never leaves a partial file in place of a good
//     one.
//   - [S3Client.DownloadFileTree] downloads every object under a prefix, and
//     [S3Client.DownloadLatestFileTree] the latest numbered run under it, as for a model saved as
//     mms_adapters/atg/00005/.
//   - [S3Client.GetObject], [S3Client.ObjectExists], [S3Client.ListObjects],
//     [S3Client.ListPrefixes] and [S3Client.HasModel] read and list single objects.
//
// # Writing
//
// [S3Client.PutFile], [S3Client.PutString] and [S3Client.PutDirectory] upload. Reports, text,
// audio and JSON are stored to be shown in the browser; other files to be downloaded.
// [S3Client.ClearDirectory] deletes everything under a prefix.
//
// # Signed links
//
// [S3Client.SignAudioFiles] gives each chapter of a report's audio a signed link, valid for 7
// days, so that a report saved to a desktop can still play its audio from the bucket.
package s3_datastore
