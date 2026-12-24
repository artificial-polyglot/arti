package courier

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/artificial-polyglot/arti/db"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/utility/s3_datastore"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// Courier collects what one run saves, and saves and sends it at the end. See the package comment.
type Courier struct {
	ctx         context.Context
	start       time.Time
	bucket      string
	Component   string
	username    string
	dataset     string
	run         int
	yamlContent string
	logFile     string
	databases   []string
	outputs     []db.Output
	outputKeys  []string
}

// IsCourierTest, when set, makes a test save and notify as a real run does. Under go test,
// nothing is saved or sent unless it is set.
var IsCourierTest = false

// NewCourier returns the Courier of the run whose request is yaml. It takes the username and the
// dataset name from the request, and the bucket and log file from the environment.
func NewCourier(ctx context.Context, yaml []byte) Courier {
	var b Courier
	b.ctx = ctx
	b.start = time.Now()
	b.bucket = os.Getenv("FCBH_DATASET_IO_BUCKET")
	b.Component = "arti" // default
	b.yamlContent = string(yaml)
	b.username = ParseYaml(b.yamlContent, `username`)
	b.dataset = ParseYaml(b.yamlContent, `dataset_name`)

	logFile := os.Getenv("FCBH_DATASET_LOG_FILE")
	b.AddLogFile(logFile)
	return b
}

// AddLogFile sets the run's log file, and empties it.
func (b *Courier) AddLogFile(logPath string) {
	b.logFile = logPath
	if !testing.Testing() || IsCourierTest {
		err := os.Truncate(logPath, 0)
		if err != nil {
			log.Warn(b.ctx, "Failed to truncate log file", err)
		}
	}
}

// AddDatabase adds a database to save.
func (b *Courier) AddDatabase(conn db.DBAdapter) {
	b.databases = append(b.databases, conn.DatabasePath)
}

// AddOutput adds an output file to save, from the older code, which does not name its report.
func (b *Courier) AddOutput(outputPath string) {
	if len(outputPath) > 0 {
		var out = db.Output{Component: "legacy", Report: "report", FilePath: outputPath}
		b.outputs = append(b.outputs, out)
	}
}

// AddOutputList adds the output files a module returned.
func (b *Courier) AddOutputList(output []db.Output) {
	for _, out := range output {
		b.outputs = append(b.outputs, out)
	}
}

// AddJson writes records as JSON to output's file, and adds the file to save.
func (b *Courier) AddJson(records any, output db.Output) {
	jsonData, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		log.Warn(b.ctx, err, "Failed to marshal ", output.Report)
	} else {
		err = os.WriteFile(output.FilePath, jsonData, 0644)
		if err != nil {
			log.Warn(b.ctx, err, "Failed to write ", output.FilePath)
		} else {
			b.AddOutputList([]db.Output{output})
		}
	}
}

// PersistModel uploads a newly trained model to the models bucket as the next model run.
// It is called as soon as training completes, so that later steps, which always download
// the latest model, get the one just trained.
func (b *Courier) PersistModel(prefix string, localDir string) *log.Status {
	client, status := s3_datastore.NewS3Client(b.ctx)
	if status != nil {
		return status
	}
	bucket := os.Getenv("FCBH_MODELS_BUCKET")
	lastModelRun, status := b.findLastModelRun(client, bucket, prefix)
	if status != nil {
		return status
	}
	remotePrefix := filepath.Join(prefix, fmt.Sprintf("%05d", lastModelRun+1))
	return client.PutDirectory(bucket, remotePrefix, localDir)
}

// GetOutputPaths returns the paths of the output files added so far.
func (b *Courier) GetOutputPaths() []string {
	var result []string
	for _, out := range b.outputs {
		result = append(result, out.FilePath)
	}
	return result
}

// emailLinks returns the lines of an email that link to the run's compare report, if it has one,
// and to the page of all its files, on the customer's view page.  It returns "" when the run was
// not saved, or when ARTI_VIEW_URL is not set, as on a computer that image set did not set up.
func (b *Courier) emailLinks() string {
	viewURL := strings.TrimRight(os.Getenv("ARTI_VIEW_URL"), "/")
	if viewURL == "" || b.run == 0 {
		return ""
	}
	var links []string
	for i, key := range b.outputKeys { // in the order of outputs
		out := b.outputs[i]
		if out.Component == "compare_rpt" && out.Report == "proofing_report" && filepath.Ext(key) == ".html" {
			links = append(links, "Compare report:\n"+viewURL+"/file?bucket=output&mode=open&key="+url.QueryEscape(key))
		}
	}
	run := strings.Join([]string{b.username, b.dataset, b.Component, strconv.Itoa(b.run)}, "/")
	links = append(links, "All files of this run:\n"+viewURL+"/?output="+url.QueryEscape(run))
	return strings.Join(links, "\n\n")
}

// PersistToBucket saves the request, the log, the databases, the output files, the start time,
// the duration and, when runStatus is an error, the error, as the next run of the dataset in the
// output bucket. It always returns nil: a failure to save does not change the run's result.
func (b *Courier) PersistToBucket(runStatus *log.Status) *log.Status {
	var allStatus []*log.Status
	if !testing.Testing() || IsCourierTest {
		client, status := s3_datastore.NewS3Client(b.ctx)
		if status != nil {
			return status
		}
		var run int
		run, status = b.findLastRun(client)
		allStatus = append(allStatus, status)
		run++
		b.run = run
		_, status = b.uploadString(client, run, "request", b.dataset+".yaml", b.yamlContent)
		allStatus = append(allStatus, status)
		_, status = b.uploadFile(client, run, "log", b.logFile, "text/plain", true)
		allStatus = append(allStatus, status)
		for _, database := range b.databases {
			_, status = b.uploadFile(client, run, "database", database, "application/x-sqlite3", false)
			allStatus = append(allStatus, status)
		}
		for _, output := range b.outputs {
			var mimeType string
			var inline bool
			switch strings.ToLower(filepath.Ext(output.FilePath)) {
			case ".html":
				mimeType = "text/html"
				inline = true
			case ".csv":
				mimeType = "text/csv"
				inline = true
			case ".json":
				mimeType = "text/json"
				inline = true
			default:
				mimeType = ""
				inline = false
			}
			outputKey, status2 := b.uploadFile(client, run, output.Report, output.FilePath, mimeType, inline)
			allStatus = append(allStatus, status2)
			b.outputKeys = append(b.outputKeys, outputKey)
		}
		if runStatus != nil {
			_, status = b.uploadString(client, run, "status", "Error", runStatus.String())
		}
		loc, _ := time.LoadLocation("America/Denver")
		_, status = b.uploadString(client, run, "runtime", b.start.In(loc).Format(`Mon Jan 2 2006 03:04:05 pm MST`), "")
		allStatus = append(allStatus, status)
		_, status = b.uploadString(client, run, "duration", time.Since(b.start).String(), "")
		allStatus = append(allStatus, status)
		for _, stat := range allStatus {
			if stat != nil {
				status = stat
				break
			}
		}
	}
	return nil
}

// ParseYaml returns the value of the top-level key name in yamlContent, read as text without
// decoding the YAML, or "unknown-" and name when it is missing.
func ParseYaml(yamlContent string, name string) string {
	var result string
	index := strings.Index(yamlContent, name+":")
	if index == -1 {
		result = "unknown-" + name
	} else {
		start := index + len(name) + 1
		end := strings.Index(yamlContent[start:], "\n")
		result = strings.TrimSpace(yamlContent[start : start+end])
	}
	return result
}

func (b *Courier) findLastRun(client s3_datastore.S3Client) (int, *log.Status) {
	// Prior Test output is deleted, so that we only keep the last result
	firstChar, _ := utf8.DecodeRuneInString(b.dataset)
	if testing.Testing() && b.username == "Tests" && unicode.IsDigit(firstChar) {
		prefix := b.username + "/" + b.dataset + "/"
		status := client.ClearDirectory(b.bucket, prefix)
		return 0, status
	}
	// For Non-Tests output, return the highest run # found.
	var result int
	var status *log.Status
	prefix := b.username + "/" + b.dataset + "/" + b.Component + "/"
	output, err := client.Client.ListObjectsV2(b.ctx, &s3.ListObjectsV2Input{
		Bucket: &b.bucket,
		Prefix: &prefix,
	})
	if err != nil {
		return result, log.Error(b.ctx, 500, err, "Error listing bucket objects.")
	}
	maxRun := 0
	for _, obj := range output.Contents {
		parts := strings.Split(*obj.Key, "/")
		if len(parts) < 5 {
			continue
		}
		runStr := parts[3]
		var runNum int
		runNum, err = strconv.Atoi(runStr)
		if err != nil {
			return result, log.Error(b.ctx, 500, err, "Error converting run number to int; value:", runStr)
		}
		if runNum > maxRun {
			maxRun = runNum
		}
	}
	return maxRun, status
}

// findLastModelRun returns the highest existing run number (the 5-digit
// zero-filled directory - e.g. mms_adapters/atg/00001/ - one level below
// prefix) so the caller can upload to lastRun+1. Zero, with no error, means
// no run directories exist yet (first upload for this model/language).
func (b *Courier) findLastModelRun(client s3_datastore.S3Client, bucket string, prefix string) (int, *log.Status) {
	var result int
	prefixes, status := client.ListPrefixes(bucket, prefix+"/")
	if status != nil {
		return result, status
	}
	maxRun := 0
	for _, p := range prefixes {
		parts := strings.Split(strings.TrimSuffix(p, "/"), "/")
		runStr := parts[len(parts)-1]
		runNum, err := strconv.Atoi(runStr)
		if err != nil {
			return result, log.Error(b.ctx, 500, err, "Error converting model run number to int; value:", runStr)
		}
		if runNum > maxRun {
			maxRun = runNum
		}
	}
	return maxRun, status
}

func (b *Courier) uploadString(client s3_datastore.S3Client, run int, typ string, filename string, content string) (string, *log.Status) {
	var objectKey string
	var status *log.Status
	objectKey = b.createKey(run, typ, filename)
	status = client.PutString(b.bucket, objectKey, content)
	if status != nil {
		return objectKey, status
	}
	return objectKey, status
}

func (b *Courier) uploadFile(client s3_datastore.S3Client, run int, typ string, filePath string,
	mimeType string, inline bool) (string, *log.Status) {
	var objectKey string
	var status *log.Status
	objectKey = b.createKey(run, typ, filePath)
	status = client.PutFile(b.bucket, objectKey, filePath, mimeType, inline)
	if status != nil {
		return objectKey, status
	}
	return objectKey, status
}

func (b *Courier) createKey(run int, typ string, filename string) string {
	runStr := fmt.Sprintf("%05d", run)
	filename = filepath.Base(filename)
	return strings.Join([]string{b.username, b.dataset, b.Component, runStr, typ, filename}, "/")
}
