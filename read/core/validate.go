package core

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/artificial-polyglot/arti/generic"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
)

// ValidateTextFileWASM reads one text file the way the arti server will, using the parsers'
// []byte entry points, and returns any errors found.  It is called by request/validate's
// ValidateAllWASM, so a user sees errors in the text before a run is started.  Only USX and USFM
// files are read; with detail words the decoded scripts are also split into words.
func ValidateTextFileWASM(req request.Request, filename string, content []byte) []string {
	var errors []string
	ctx := context.Background()
	var scripts []generic.Script
	var status *log.Status
	fileExt := strings.ToLower(filepath.Ext(filename))
	switch fileExt {
	case ".usx":
		scripts, status = USXDecodeBytes(ctx, content, filename)
	case ".sfm", ".usfm":
		scripts, status = USFMDecodeBytes(ctx, content, filename, "")
	default:
		return nil
	}
	if status != nil {
		return append(errors, statusMessage(filename, status))
	}
	if req.Detail.Words {
		status = WordDecodeScripts(ctx, scripts)
		if status != nil {
			errors = append(errors, statusMessage(filename, status))
		}
	}
	return errors
}

// statusMessage is the text shown to the user.  log.Error keeps the parser's own error, such as
// the line and column of an XML error, in Err, apart from the Message.
func statusMessage(filename string, status *log.Status) string {
	msg := status.Message
	if !strings.Contains(msg, filename) {
		msg = filename + ": " + msg
	}
	if status.Err != "" {
		msg += ": " + status.Err
	}
	return msg
}
