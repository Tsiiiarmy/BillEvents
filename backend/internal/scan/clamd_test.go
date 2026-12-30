package scan

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/joho/godotenv"
)

// Talks to the real ClamAV. Skipped when it isn't set up or isn't running.
func TestRealClamAV(t *testing.T) {
	_ = godotenv.Load("../../.env") // tests run in this folder; .env is two folders up
	addr := os.Getenv("CLAMAV_ADDR")
	if addr == "" {
		t.Skip("CLAMAV_ADDR not set; skipping")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := New(addr)
	if err := c.Ping(ctx); err != nil {
		t.Skipf("ClamAV is not running: %v", err)
	}

	if virus, err := c.Scan(ctx, []byte("%PDF-1.4 a perfectly normal file")); err != nil || virus != "" {
		t.Errorf("clean file: virus = %q, err = %v", virus, err)
	}

	// EICAR: a harmless text every antivirus agrees to call a virus. Kept in pieces
	// so Windows Defender doesn't remove this file.
	eicar := strings.Join([]string{`X5O!P%@AP[4\PZX54(P^)7CC)7}`, `$EICAR-STANDARD-`, `ANTIVIRUS-TEST-FILE!$H+H*`}, "")
	if virus, err := c.Scan(ctx, []byte(eicar)); err != nil || virus == "" {
		t.Errorf("test virus: virus = %q, err = %v, want a name", virus, err)
	}
}

func TestNoScannerIsAnErrorNotClean(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := New("localhost:1").Scan(ctx, []byte("x")); err == nil {
		t.Error("a missing scanner must be an error")
	}
}
