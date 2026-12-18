package input

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadToDBLocation_S3(t *testing.T) {
	ctx := context.Background()
	username := "Tests"
	project := "17a_mms_adapter"
	localDBPath := filepath.Join(os.Getenv("FCBH_DATASET_DB"), username, project+".db")
	err := os.RemoveAll(localDBPath)
	if err != nil {
		t.Fatal(err)
	}
	s3Name := "s3://arti-input/17a_mms_adapter_test_data/" + project + ".db"
	resultName, status := DownloadToDBLocation(ctx, s3Name, username)
	if status != nil {
		t.Error(status)
	}
	if resultName != project {
		t.Error("Result path is not correct")
	}
	info, err := os.Stat(localDBPath)
	if err != nil {
		t.Error(err)
	}
	if info.Size() != 1396736 {
		t.Error("File is expected to be 1396736, but is", info.Size())
	}
}

// TestDownloadToDBLocation_File checks that a file:// database is moved into
// FCBH_DATASET_DB/{username}.
func TestDownloadToDBLocation_File(t *testing.T) {
	src := t.TempDir()
	dbDir := t.TempDir()
	t.Setenv("FCBH_DATASET_DB", dbDir)
	if err := os.MkdirAll(filepath.Join(dbDir, "test_user"), 0o755); err != nil {
		t.Fatal(err)
	}
	srcPath := filepath.Join(src, "N2TEST.db")
	if err := os.WriteFile(srcPath, []byte("db"), 0o644); err != nil {
		t.Fatal(err)
	}
	name, status := DownloadToDBLocation(context.Background(), "file://"+srcPath, "test_user")
	if status != nil {
		t.Fatal(status)
	}
	if name != "N2TEST" {
		t.Errorf("name = %q, want N2TEST", name)
	}
	if _, err := os.Stat(filepath.Join(dbDir, "test_user", "N2TEST.db")); err != nil {
		t.Error("database not moved:", err)
	}
}
