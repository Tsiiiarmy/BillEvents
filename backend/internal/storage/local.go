// Package storage keeps uploaded files. Today: a folder on this machine.
// Later: BillPay's file storage, behind the same three methods.
package storage

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// Only names WE generate are ever accepted: 32 hex characters and a known extension.
var keyFormat = regexp.MustCompile(`^[a-f0-9]{32}\.(jpg|png|pdf)$`)

type Local struct{ dir string }

func NewLocal(dir string) (*Local, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create upload folder: %w", err)
	}
	return &Local{dir: dir}, nil
}

// NewKey returns a random file name like "3fa9…c1.jpg". ext is "jpg", "png" or "pdf".
func NewKey(ext string) string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(b) + "." + ext
}

// Save writes a new file. It refuses to overwrite an existing one.
func (l *Local) Save(key string, r io.Reader) error {
	path, ok := l.Path(key)
	if !ok {
		return errors.New("storage: invalid key")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return fmt.Errorf("storage: create: %w", err)
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(path) // never leave half a file behind
		return fmt.Errorf("storage: write: %w", err)
	}
	return f.Close()
}

// Delete removes a file. A file that is already gone is not an error.
func (l *Local) Delete(key string) error {
	path, ok := l.Path(key)
	if !ok {
		return errors.New("storage: invalid key")
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("storage: delete: %w", err)
	}
	return nil
}

// Path returns where a key lives on disk. ok is false for anything that isn't one of our keys,
// so "../../secret" can never reach the file system.
func (l *Local) Path(key string) (string, bool) {
	if !keyFormat.MatchString(key) {
		return "", false
	}
	return filepath.Join(l.dir, key), true
}
