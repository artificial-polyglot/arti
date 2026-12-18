package input

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"github.com/artificial-polyglot/arti/generic"
	log "github.com/artificial-polyglot/arti/logger"
)

/*
PostFiles contains the filenames of the files posted to the server using a mulipart form.
The key in the form should be "text" or "audio", and it ends in text or audio file set.
*/

// PostFiles holds the files posted with a request to the older API server, in a temporary folder.
type PostFiles struct {
	ctx   context.Context
	dir   string
	text  []generic.InputFile
	audio []generic.InputFile
}

// NewPostFiles makes the temporary folder, in FCBH_DATASET_TMP.
func NewPostFiles(ctx context.Context) PostFiles {
	var p PostFiles
	p.ctx = ctx
	var err error
	p.dir, err = os.MkdirTemp(os.Getenv("FCBH_DATASET_TMP"), "post*")
	if err != nil {
		log.Warn(ctx, "Failed to create temp dir under", os.Getenv("FCBH_DATASET_TMP"), ":", err)
	}
	return p
}

// ReadFile saves a posted file, of type "text" or "audio", in the folder.
func (p *PostFiles) ReadFile(ftype string, source io.Reader, filename string) *log.Status {
	var status *log.Status
	var file generic.InputFile
	target, err := os.Create(filepath.Join(p.dir, filename))
	if err != nil {
		return log.Error(p.ctx, 500, err, "Failed to create temp file for uploaded content:", filename)
	}
	defer target.Close()
	_, err = io.Copy(target, source)
	if err != nil {
		return log.Error(p.ctx, 500, err, "Failed to save uploaded file:", filename)
	}
	file.Filename = filename
	file.Directory = filepath.Dir(target.Name())
	if ftype == "text" {
		p.text = append(p.text, file)
	} else if ftype == "audio" {
		p.audio = append(p.audio, file)
	} else {
		status = log.ErrorNoErr(p.ctx, 400, "Invalid file type for uploaded file; expected 'text' or 'audio', got:", ftype)
	}
	return status
}

// PostInput returns the posted files of type "text" or "audio".
func (p *PostFiles) PostInput(ftype string) ([]generic.InputFile, *log.Status) {
	var files []generic.InputFile
	if ftype == "text" {
		files = p.text
	} else if ftype == "audio" {
		files = p.audio
	}
	return files, nil
}

// RemoveDir removes the folder and its files.
func (p *PostFiles) RemoveDir() {
	_ = os.RemoveAll(p.dir)
}
