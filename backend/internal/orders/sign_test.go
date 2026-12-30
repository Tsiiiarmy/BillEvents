package orders

import (
	"strings"
	"testing"
)

func TestSignedTickets(t *testing.T) {
	ours, err := NewSigner("a-test-key-that-is-long-enough-123456")
	if err != nil {
		t.Fatal(err)
	}
	theirs, _ := NewSigner("some-other-key-that-is-long-enough-99")
	token := ours.Token("4JTN-9QKD-2MR7")

	if code, ok := ours.Verify(token); !ok || code != "4JTN-9QKD-2MR7" {
		t.Fatalf("our own token: code=%q ok=%v", code, ok)
	}

	forgeries := map[string]string{
		"a different ticket with this signature": strings.Replace(token, "4JTN", "4JTM", 1),
		"signed with another key":                theirs.Token("4JTN-9QKD-2MR7"),
		"signature cut off":                      token[:len(token)-3],
		"no signature":                           "BE1.4JTN-9QKD-2MR7",
		"the old plain QR":                       "BE1|BE-GPMXYV|4JTN-9QKD-2MR7",
		"not a ticket":                           "https://example.com",
		"empty":                                  "",
	}
	for name, forged := range forgeries {
		if _, ok := ours.Verify(forged); ok {
			t.Errorf("%s: accepted %q", name, forged)
		}
	}

	if _, err := NewSigner("short"); err == nil {
		t.Error("a short key was accepted")
	}
}
