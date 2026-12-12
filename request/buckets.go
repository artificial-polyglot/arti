package request

import (
	"fmt"
	"strings"
)

// BucketWords maps the words a request uses in place of bucket names (s3://Input/..., see
// cmd/article/SPEC.md 3.9) to the environment variable that holds the job's bucket for each.
// The words are capitalized and S3/R2 bucket names are lower case, so a word can never be a
// real bucket.
var BucketWords = map[string]string{
	"Input":  "FCBH_DATASET_IN_BUCKET",
	"Output": "FCBH_DATASET_IO_BUCKET",
	"Models": "FCBH_MODELS_BUCKET",
}

const s3Scheme = "s3://"

// ResolveBucket checks the bucket of an s3:// path and replaces a bucket word with the job's
// bucket, which lookup gives for a variable name (os.Getenv in arti).  A path that is not s3://
// is returned unchanged.
//
// With keepWords (validate.wasm, which has no job), a word is accepted and left as it is.
// Otherwise a word whose bucket is not set is an error.
//
// Until stage 5 (SPEC section 8) a real bucket name is also accepted when it equals one of the
// job's own buckets, so the saved requests that name arti-input etc. still run.  Any other bucket
// is an error, so a request can't reach a bucket the job wasn't given.
func ResolveBucket(path string, lookup func(string) string, keepWords bool) (string, error) {
	rest, ok := strings.CutPrefix(path, s3Scheme)
	if !ok {
		return path, nil
	}
	bucket, key, _ := strings.Cut(rest, "/")
	if envName, isWord := BucketWords[bucket]; isWord {
		if keepWords {
			return path, nil
		}
		name := lookup(envName)
		if name == "" {
			return path, fmt.Errorf("%s: the job has no %s bucket (%s is not set)", path, bucket, envName)
		}
		return s3Scheme + name + "/" + key, nil
	}
	if bucket != "" {
		for _, envName := range BucketWords {
			if lookup(envName) == bucket {
				return path, nil
			}
		}
	}
	return path, fmt.Errorf("%s: an s3:// path must start with s3://Input/, s3://Output/ or s3://Models/", path)
}

// ResolveBuckets applies ResolveBucket to every s3:// path in the request, replacing the words in
// place, and returns one message per path refused.
func ResolveBuckets(req *Request, lookup func(string) string, keepWords bool) []string {
	var errs []string
	for _, field := range []struct {
		name string
		path *string
	}{
		{"database.aws_s3", &req.Database.AWSS3},
		{"audio_data.aws_s3", &req.AudioData.AWSS3},
		{"text_data.aws_s3", &req.TextData.AWSS3},
	} {
		resolved, err := ResolveBucket(*field.path, lookup, keepWords)
		if err != nil {
			errs = append(errs, field.name+": "+err.Error())
			continue
		}
		*field.path = resolved
	}
	return errs
}
