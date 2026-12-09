package store

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRunDirIsPrivate(t *testing.T) {
	t.Setenv("NEXTREFUEL_HOME", t.TempDir())
	dir, err := RunDir()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(dir) != Dir() {
		t.Fatalf("pasta fora do NextRefuel: %s", dir)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(dir)
		if info.Mode().Perm() != 0o700 {
			t.Fatalf("permissão %v", info.Mode().Perm())
		}
	}
}

func TestReplaceFileLeavesNoTemp(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "estado.json")
	for i := 0; i < 3; i++ {
		if err := replaceFile(file, []byte(`{"n":1}`)); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("sobraram arquivos: %v", entries)
	}
}
