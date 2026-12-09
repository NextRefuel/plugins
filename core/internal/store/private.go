package store

import (
	"os"
	"path/filepath"
	"time"
)

func writePrivate(file string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return replaceFile(file, data)
}

// replaceFile grava num temporário com nome único e troca de nome, para nunca deixar o
// arquivo pela metade nem dois processos escreverem no mesmo temporário. No Windows a troca
// falha enquanto outro processo lê o arquivo: tenta de novo algumas vezes.
func replaceFile(file string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(file), filepath.Base(file)+".*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name) // não sobra nada se algo falhar; depois da troca, não existe mais
	if err := tmp.Chmod(0o600); err != nil && !isWindows() {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	for attempt := 0; ; attempt++ {
		err = os.Rename(name, file)
		if err == nil || attempt == 4 {
			return err
		}
		time.Sleep(time.Duration(20*(attempt+1)) * time.Millisecond)
	}
}
