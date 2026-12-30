package httpapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const scanTimeout = 15 * time.Second

var (
	errUnsafeFile  = errors.New("the file looks unsafe")
	errScannerDown = errors.New("the virus scanner did not answer")
)

// Scanner checks a file. *scan.Clamd fits.
type Scanner interface {
	Scan(ctx context.Context, data []byte) (virus string, err error)
}

// scannedStore is a MediaStore that refuses to save what the scanner doesn't clear.
type scannedStore struct {
	MediaStore
	scanner Scanner
	logger  *slog.Logger
}

// ScanUploads puts the scanner in front of a store. No scanner = the store as it is.
func ScanUploads(store MediaStore, scanner Scanner, logger *slog.Logger) MediaStore {
	if scanner == nil {
		return store
	}
	return scannedStore{MediaStore: store, scanner: scanner, logger: logger}
}

func (s scannedStore) Save(key string, r io.Reader) error {
	data, err := io.ReadAll(r) // already limited to a few MB by the handlers
	if err != nil {
		return fmt.Errorf("read upload: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), scanTimeout)
	defer cancel()

	virus, err := s.scanner.Scan(ctx, data)
	if err != nil {
		s.logger.Error("virus scan failed, upload refused", "error", err)
		return errScannerDown
	}
	if virus != "" {
		s.logger.Warn("unsafe upload refused", "virus", virus, "bytes", len(data))
		return errUnsafeFile
	}
	return s.MediaStore.Save(key, bytes.NewReader(data))
}

// answerUnsafe answers the request when the scanner was the reason a save failed.
func answerUnsafe(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, errUnsafeFile):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "This file looks unsafe, so it wasn’t accepted. Please choose another file"})
	case errors.Is(err, errScannerDown):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "We can’t check files right now. Please try again in a few minutes"})
	default:
		return false
	}
	return true
}
