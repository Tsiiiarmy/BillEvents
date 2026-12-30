package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"billevents/backend/internal/storage"
)

type fakeScanner struct {
	virus string
	err   error
}

func (f fakeScanner) Scan(context.Context, []byte) (string, error) { return f.virus, f.err }

func TestOnlyCleanFilesAreSaved(t *testing.T) {
	cases := []struct {
		name    string
		scanner fakeScanner
		want    error
	}{
		{"clean", fakeScanner{}, nil},
		{"virus", fakeScanner{virus: "Test-Virus"}, errUnsafeFile},
		{"scanner down", fakeScanner{err: errors.New("connection refused")}, errScannerDown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			local, err := storage.NewLocal(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			store := ScanUploads(local, tc.scanner, slog.New(slog.NewTextHandler(io.Discard, nil)))
			key := storage.NewKey("pdf")
			if err := store.Save(key, strings.NewReader("hello")); !errors.Is(err, tc.want) {
				t.Fatalf("Save = %v, want %v", err, tc.want)
			}
			path, _ := local.Path(key)
			_, statErr := os.Stat(path)
			if saved := statErr == nil; saved != (tc.want == nil) {
				t.Errorf("file on disk = %v", saved)
			}
		})
	}
}
