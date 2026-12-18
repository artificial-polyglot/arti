package uroman

import (
	"context"
	"os"
	"path/filepath"

	"github.com/artificial-polyglot/arti/db"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/utility/stdio_exec"
)

// EnsureUroman fills the uroman column of the scripts table when its romanized text is less than
// about 83% of the length of the script text, as when it was never filled.
func EnsureUroman(conn db.DBAdapter, lang string) *log.Status {
	hasUroman, status := checkUroman(conn)
	if status != nil {
		return status
	}
	if !hasUroman {
		status = updateUroman(conn, lang)
	}
	return status
}

func checkUroman(conn db.DBAdapter) (bool, *log.Status) {
	var result bool
	textLen, status := conn.SelectScalarInt("SELECT sum(length(script_text)) FROM scripts")
	if status != nil {
		return result, status
	}
	uromanLen, status := conn.SelectScalarInt("SELECT sum(length(uroman)) FROM scripts")
	if status != nil {
		return result, status
	}
	return float64(uromanLen)*1.2 >= float64(textLen), status
}

func updateUroman(conn db.DBAdapter, lang string) *log.Status {
	scripts, status := conn.SelectScripts()
	if status != nil {
		return status
	}
	scripts, status = setUroman(conn.Ctx, scripts, lang)
	if status != nil {
		return status
	}
	_, status = conn.UpdateUromanText(scripts)
	return status
}

func setUroman(ctx context.Context, linesIn []db.Script, lang string) ([]db.Script, *log.Status) {
	lines := linesIn
	uroman, status := stdio_exec.NewStdioExec(ctx, os.Getenv(`FCBH_MMS_ADAPTER_PYTHON`), ScriptPath(), "-l", lang)
	if status != nil {
		return lines, status
	}
	defer uroman.Close()
	for i := range lines {
		lines[i].URoman, status = uroman.Process(lines[i].ScriptText)
		if status != nil {
			return lines, status
		}
	}
	return lines, status
}

// ScriptPath returns the path of uroman_stdio.py, under GOPROJ.
func ScriptPath() string {
	return filepath.Join(os.Getenv("GOPROJ"), "utility", "uroman", "uroman_stdio.py")
}
