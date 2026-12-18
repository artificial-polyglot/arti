package s3_datastore

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/artificial-polyglot/arti/generic"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// SignAudioURL returns a signed link to the audio filename at baseURL, s3:// or file://.
//
// Deprecated: nothing in Arti uses this; it is kept for now and may be removed.
func (t S3Client) SignAudioURL(baseURL string, filename string) string {
	if strings.HasPrefix(baseURL, "file://") {
		baseURL = baseURL[7:]
		return filepath.Join(baseURL, filename)
	}
	if strings.HasPrefix(baseURL, "s3://") {
		baseURL = baseURL[5:]
		slash := strings.Index(baseURL, "/")
		bucket := baseURL[0:slash]
		prefix := baseURL[slash+1:]
		var objectKey string
		if strings.HasSuffix(prefix, "/") {
			objectKey = prefix + filename
		} else {
			objectKey = prefix + "/" + filename
		}
		return t.SignS3AudioURL(bucket, objectKey)
	}
	return filepath.Join(baseURL, filename)
}

// SignS3AudioURL returns a link to the audio object key in bucket, signed to be valid for 7 days,
// or "" if it cannot be signed.
func (t S3Client) SignS3AudioURL(bucket string, objectKey string) string {
	ps := s3.NewPresignClient(t.Client)
	signed, err := ps.PresignGetObject(t.ctx, &s3.GetObjectInput{
		Bucket:                     aws.String(bucket),
		Key:                        aws.String(objectKey),
		ResponseContentType:        aws.String("audio/mpeg"),
		ResponseContentDisposition: aws.String("inline"),
	}, s3.WithPresignExpires(time.Hour*24*7))
	if err != nil {
		log.Warn(t.ctx, "Unable to create presigned URL for", bucket, objectKey, err)
		return ""
	}
	return signed.URL
}

// SignAudioFiles sets the SignedURL of each audio file in files.
func (t S3Client) SignAudioFiles(files map[string]generic.AudioFile) {
	for key, file := range files {
		file.SignedURL = t.SignS3AudioURL(file.Bucket, file.ObjectKey)
		files[key] = file
	}
}
