package request

import (
	"strings"
	"testing"
)

func jobBuckets(name string) string {
	return map[string]string{
		"FCBH_DATASET_IN_BUCKET": "cust-input",
		"FCBH_DATASET_IO_BUCKET": "cust-output",
		"FCBH_MODELS_BUCKET":     "cust-models",
	}[name]
}

func TestResolveBucket(t *testing.T) {
	cases := []struct {
		path, want, err string
		keepWords       bool
	}{
		{path: "s3://Input/MyFolder/audio/*.mp3", want: "s3://cust-input/MyFolder/audio/*.mp3"},
		{path: "s3://Output/a/b.db", want: "s3://cust-output/a/b.db"},
		{path: "s3://Models/x", want: "s3://cust-models/x"},
		{path: "s3://Input/MyFolder/*.mp3", want: "s3://Input/MyFolder/*.mp3", keepWords: true},
		{path: "", want: ""},
		{path: "file:///tmp/x.db", want: "file:///tmp/x.db"},
		// a real name is refused, even the job's own bucket
		{path: "s3://cust-input/MyFolder/*.mp3", err: "must start with s3://Input/"},
		{path: "s3://cust-input/MyFolder/*.mp3", err: "must start with s3://Input/", keepWords: true},
		{path: "s3://other-input/MyFolder/*.mp3", err: "must start with s3://Input/"},
		{path: "s3://input/MyFolder/*.mp3", err: "must start with s3://Input/"},
		{path: "s3:///x", err: "must start with s3://Input/"},
	}
	for _, c := range cases {
		got, err := resolveBucket(c.path, jobBuckets, c.keepWords)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: error %v, want %q", c.path, err, c.err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.path, got, err, c.want)
		}
	}
}

func TestResolveBucketsWithoutJobBucket(t *testing.T) {
	req := Request{}
	req.AudioData.AWSS3 = "s3://Input/A/*.mp3"
	req.TextData.AWSS3 = "s3://elsewhere/T/*.usx"
	req.Compare.BaseDataset = "s3://elsewhere/base.db"
	errs := ResolveBuckets(&req, func(string) string { return "" }, false)
	if len(errs) != 3 || !strings.Contains(errs[0], "audio_data.aws_s3") || !strings.Contains(errs[0], "FCBH_DATASET_IN_BUCKET is not set") ||
		!strings.Contains(errs[1], "text_data.aws_s3") || !strings.Contains(errs[2], "compare.base_dataset") {
		t.Errorf("errors %q", errs)
	}
	req = Request{}
	req.Compare.BaseDataset = "N2ATGMLT" // a dataset name, not a path, is left alone
	if errs := ResolveBuckets(&req, jobBuckets, false); len(errs) != 0 || req.Compare.BaseDataset != "N2ATGMLT" {
		t.Errorf("dataset name: %q, %q", errs, req.Compare.BaseDataset)
	}
}
