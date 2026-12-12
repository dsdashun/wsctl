package filewrite

import (
	"crypto/rand"
	"os"
	"path/filepath"
)

// Atomic replaces a file through a sibling temporary file inside root.
func Atomic(root *os.Root, name string, data []byte) error {
	temp := filepath.Join(filepath.Dir(name), ".wsctl-"+rand.Text())
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return root.Rename(temp, name)
}
