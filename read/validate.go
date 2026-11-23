package read

import (
	"path/filepath"
	"strings"

	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
)

func ValidateTextFileWASM(req request.Request, filename string, content []byte) []string {
	var errors []string
	fileExt := strings.ToLower(filepath.Ext(filename))
	if fileExt == "usx" {
		status := USXDecode(content)
		if status != nil {
			errors = append(errors, status.Message)
		}
	} else if fileExt == "sfm" || fileExt == "usfm" {
		status := USFMDecode(content)
		if status != nil {
			errors = append(errors, status.Message)
		}
	}
	//if req.Detail.Words {
	//	status := WordDecode(content)
	//	if status != nil {
	//		errors = append(errors, status.Message)
	//	}
	//}
	return errors
}

func USXDecode(content []byte) *log.Status {
	return nil
}

func USFMDecode(content []byte) *log.Status {
	return nil
}
