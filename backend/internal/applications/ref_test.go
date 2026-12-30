package applications

import (
	"regexp"
	"testing"
)

// "APP-" then 6 characters from our alphabet (no 0, 1, I or O).
var refPattern = regexp.MustCompile(`^APP-[2-9A-HJ-NP-Z]{6}$`)

func TestNewRefFormat(t *testing.T) {
	for i := 0; i < 1000; i++ {
		if ref := NewRef(); !refPattern.MatchString(ref) {
			t.Fatalf("bad ref %q", ref)
		}
	}
}
