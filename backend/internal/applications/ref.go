// Package applications saves and reads organizer applications.
package applications

import "crypto/rand"

// 32 characters with no 0/O or 1/I, so refs are easy to read out on the phone.
const refAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

// NewRef returns a random reference like "APP-7KQ2MX".
func NewRef() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error()) // the operating system itself is broken
	}
	for i := range b {
		b[i] = refAlphabet[int(b[i])%len(refAlphabet)]
	}
	return "APP-" + string(b)
}
