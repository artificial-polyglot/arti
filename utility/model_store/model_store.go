// Package model_store finds the trained model a run uses in the models bucket.
//
// Trained models are kept under {model_base}/{dataset_name}/{version}, for example
// facebook-mms-1b/P2LBEBTI/00001.  Models trained before that were kept by language,
// {model_base}/{language_iso}/{version}, and are not moved.  A run uses its own dataset's
// model, or else the newest model in its language folder that was trained on the same
// dataset, as told by that version's arti_request.yaml.  A model trained on another dataset
// of the same language, such as an NT model for an OT dataset, is never used.
package model_store

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
	"github.com/artificial-polyglot/arti/utility/s3_datastore"
	"gopkg.in/yaml.v3"
)

// Model is one version of a trained model in the models bucket.
type Model struct {
	Prefix   string // the model's folder, without the version: facebook-mms-1b/P2LBEBTI
	Version  string // the version folder: 00001
	LocalDir string // where the model is downloaded to, or trained into
	Fallback bool   // true when it was found in the language folder
}

// DatasetModel is where a dataset's newly trained model is written, locally and in the bucket.
func DatasetModel(modelBase string, datasetName string) (prefix string, localDir string) {
	return request.ModelS3PrefixAndPath(modelBase, datasetName)
}

// Find returns the model a run of datasetName uses: the newest version in its dataset folder,
// or else the newest version in the langISO folder whose arti_request.yaml has the same
// dataset_name.  found is false when there is neither.
func Find(ctx context.Context, client s3_datastore.S3Client, bucket string, modelBase string,
	datasetName string, langISO string) (model Model, found bool, status *log.Status) {
	if datasetName != `` {
		prefix, localDir := DatasetModel(modelBase, datasetName)
		versions, status := listVersions(client, bucket, prefix)
		if status != nil {
			return model, false, status
		}
		for _, version := range versions {
			has, status := client.HasModel(bucket, prefix+"/"+version)
			if status != nil {
				return model, false, status
			}
			if has {
				return Model{Prefix: prefix, Version: version, LocalDir: localDir}, true, nil
			}
		}
	}
	prefix, localDir := request.ModelS3PrefixAndPath(modelBase, langISO)
	versions, status := listVersions(client, bucket, prefix)
	if status != nil {
		return model, false, status
	}
	for _, version := range versions {
		trainedOn, status := trainedDataset(client, bucket, prefix+"/"+version)
		if status != nil {
			return model, false, status
		}
		if trainedOn == `` || trainedOn != datasetName {
			continue
		}
		has, status := client.HasModel(bucket, prefix+"/"+version)
		if status != nil {
			return model, false, status
		}
		if has {
			return Model{Prefix: prefix, Version: version, LocalDir: localDir, Fallback: true}, true, nil
		}
	}
	return model, false, nil
}

// Download finds the model a run uses and downloads it.  It is an error when there is none.
func Download(ctx context.Context, bucket string, modelBase string, datasetName string,
	langISO string) (Model, *log.Status) {
	client, status := s3_datastore.NewS3Client(ctx)
	if status != nil {
		return Model{}, status
	}
	model, found, status := Find(ctx, client, bucket, modelBase, datasetName, langISO)
	if status != nil {
		return model, status
	}
	if !found {
		datasetPrefix, _ := DatasetModel(modelBase, datasetName)
		langPrefix, _ := request.ModelS3PrefixAndPath(modelBase, langISO)
		return model, log.ErrorNoErr(ctx, 400, "There is no trained", modelBase, "model for", datasetName,
			"in", datasetPrefix, "and none trained on", datasetName, "in", langPrefix)
	}
	log.Info(ctx, "Using model", model.Prefix+"/"+model.Version)
	status = client.DownloadFileTree(bucket, model.Prefix+"/"+model.Version+"/", model.LocalDir)
	return model, status
}

// LocalDir is the local directory of the model a run used: its dataset folder if a model was
// trained or downloaded there (it has a training_info.json), else its language folder.  It reads
// only the local disk.
func LocalDir(modelBase string, datasetName string, langISO string) string {
	_, datasetDir := DatasetModel(modelBase, datasetName)
	if datasetName != `` {
		if _, err := os.Stat(filepath.Join(datasetDir, "training_info.json")); err == nil {
			return datasetDir
		}
	}
	_, langDir := request.ModelS3PrefixAndPath(modelBase, langISO)
	return langDir
}

// listVersions returns the 5-digit version folders under prefix, newest first.
func listVersions(client s3_datastore.S3Client, bucket string, prefix string) ([]string, *log.Status) {
	prefixes, status := client.ListPrefixes(bucket, strings.TrimSuffix(prefix, "/")+"/")
	if status != nil {
		return nil, status
	}
	var versions []string
	for _, p := range prefixes {
		parts := strings.Split(strings.TrimSuffix(p, "/"), "/")
		if isVersion(parts[len(parts)-1]) {
			versions = append(versions, parts[len(parts)-1])
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(versions))) // zero-filled, so string order is number order
	return versions, nil
}

// trainedDataset reads dataset_name from a version's arti_request.yaml; "" when it has none.
func trainedDataset(client s3_datastore.S3Client, bucket string, versionPrefix string) (string, *log.Status) {
	key := versionPrefix + "/arti_request.yaml"
	exists, status := client.ObjectExists(bucket, key)
	if status != nil || !exists {
		return ``, status
	}
	content, status := client.GetObject(bucket, key)
	if status != nil {
		return ``, status
	}
	var req struct {
		DatasetName string `yaml:"dataset_name"`
	}
	if err := yaml.Unmarshal(content, &req); err != nil {
		return ``, nil // an unreadable request is treated as another dataset's
	}
	return req.DatasetName, nil
}

func isVersion(s string) bool {
	if len(s) != 5 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
