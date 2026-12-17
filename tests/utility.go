package tests

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/artificial-polyglot/arti/controller"
	"github.com/artificial-polyglot/arti/courier"
	"github.com/artificial-polyglot/arti/db"
	"github.com/artificial-polyglot/arti/request"
)

const (
	// Deprecated: nothing in Arti uses this; it is kept for now and may be removed.
	HOST = `http://localhost:8080/`
	// Deprecated: nothing in Arti uses this; it is kept for now and may be removed.
	UPLOADHOST = `http://localhost:7777/upload`
	// Deprecated: nothing in Arti uses this; it is kept for now and may be removed.
	OUTPUT = `/Users/gary/FCBH2024/systemtest/`
)

type SqliteTest struct {
	Query string
	Count int
}

// DirectSqlTest requires a sqlite database as output to perform tests on the result
func DirectSqlTest(request string, tests []SqliteTest, t *testing.T) string {
	output, status := controller.CLIProcessEntry([]byte(request))
	if status != nil {
		fmt.Println(status.Trace)
		t.Fatal(status)
	}
	if len(output.FilePaths) > 0 {
		fmt.Println(output.Directory)
	}
	for _, file := range output.FilePaths {
		fmt.Println(file)
	}
	username := courier.ParseYaml(request, `username`)
	dataset := courier.ParseYaml(request, `dataset_name`)
	database := filepath.Join(os.Getenv("FCBH_DATASET_DB"), username, dataset)
	conn, err := sql.Open("sqlite", database+".db")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var count int
	for _, tst := range tests {
		count = selectScalarInt(conn, tst.Query, t)
		if count != tst.Count {
			t.Error("Count was " + strconv.Itoa(count) + ", expected " + strconv.Itoa(tst.Count) + " ON: " + tst.Query)
		}
	}
	return database
}

func selectScalarInt(conn *sql.DB, sql string, t *testing.T) int {
	var count int
	rows, err := conn.Query(sql)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		err = rows.Scan(&count)
		if err != nil {
			t.Fatal(err)
		}
	}
	err = rows.Err()
	if err != nil {
		t.Fatal(err)
	}
	return count
}

// Deprecated: nothing in Arti uses this; it is kept for now and may be removed.
func CLIExec(requestYaml string, t *testing.T) (string, string) {
	file, err := os.CreateTemp(os.Getenv(`FCBH_DATASET_TMP`), `request`+"_*.yaml")
	if err != nil {
		t.Error(err)
	}
	_, _ = file.Write([]byte(requestYaml))
	_ = file.Close()
	var cmd = exec.Command(`go`, `run`, `../controller/dataset_cli/dataset.go`, file.Name())
	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf
	err = cmd.Run()
	if err != nil {
		t.Error(err.Error())
	}
	_ = os.Remove(file.Name())
	return stdoutBuf.String(), stderrBuf.String()
}

func extractFilename(stdout string) string {
	var filename string
	start := strings.Index(stdout, `Success:`)
	if start > -1 {
		start += 9
		end := strings.Index(stdout[start:], "\n")
		filename = strings.TrimSpace(stdout[start : start+end])
	}
	return filename
}

// Deprecated: nothing in Arti uses this; it is kept for now and may be removed.
func NumCVSLines(content []byte, t *testing.T) int {
	file := bytes.NewReader(content)
	reader := csv.NewReader(file)
	return numCVSLineGeneric(reader, t)
}

func numCVSFileLines(filename string, t *testing.T) int {
	file, err := os.Open(filename)
	if err != nil {
		t.Error(err)
	}
	reader := csv.NewReader(file)
	return numCVSLineGeneric(reader, t)
}

func numCVSLineGeneric(reader *csv.Reader, t *testing.T) int {
	count := 0
	for {
		_, err := reader.Read()
		if err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		count++
	}
	return count
}

func numJSONFileLines(filename string, t *testing.T) int {
	content, err := os.ReadFile(filename)
	if err != nil {
		t.Error(err)
	}
	return numJSONLines(content, t)
}

func numJSONLines(content []byte, t *testing.T) int {
	var response []map[string]any
	err := json.Unmarshal(content, &response)
	if err != nil {
		t.Error(err)
	}
	count := len(response)
	return count
}

func numHTMLFileLines(filename string, t *testing.T) int {
	//count := 0
	content, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	records := strings.Split(string(content), "<tr>")
	return len(records) - 2
}

func identTest(name string, t *testing.T, textType request.MediaType, textOTId string,
	textNTId string, audioOTId string, audioNTId string, language string) {
	user := request.GetTestUser()
	conn, status := db.NewerDBAdapter(context.TODO(), false, user, name)
	if status != nil {
		t.Fatal(status)
	}
	ident, status := conn.SelectIdent()
	if status != nil {
		t.Fatal(status)
	}
	conn.Close()
	if ident.TextSource != textType {
		t.Error(`TextSource expected`, textType, `found`, ident.TextSource)
	}
	if ident.TextOTId != textOTId {
		t.Error(`TextOTId expected`, textOTId, `found`, ident.TextOTId)
	}
	if ident.TextNTId != textNTId {
		t.Error(`TextNTId expected`, textNTId, `found`, ident.TextNTId)
	}
	if ident.AudioOTId != audioOTId {
		t.Error(`AudioOTId expected`, audioOTId, `found`, ident.AudioOTId)
	}
	if ident.AudioNTId != audioNTId {
		t.Error(`AudioNTId expected`, audioNTId, `found`, ident.AudioNTId)
	}
	if ident.LanguageISO != language {
		t.Error(`LanguageISO expected`, language, `found`, ident.LanguageISO)
	}
}
