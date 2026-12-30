// Package orders sells tickets: reserving stock, taking orders, issuing tickets.
package orders

import "crypto/rand"

// The BillEvents service fee. PLACEHOLDERS until the business sets real terms;
// they move to the back office Configuration module later.
const (
	feePercent   = 5
	feeMinSantim = 10 * 100  // 10 birr per ticket
	feeMaxSantim = 150 * 100 // 150 birr per ticket
)

// FeeFor returns the service fee for ONE ticket, in santim. Free tickets carry no fee.
// Whole-number arithmetic only: money never touches floating point.
func FeeFor(priceSantim int64) int64 {
	if priceSantim == 0 {
		return 0
	}
	fee := (priceSantim*feePercent + 50) / 100 // +50 rounds to the nearest santim
	return max(feeMinSantim, min(fee, feeMaxSantim))
}

// 32 characters with no 0/O or 1/I, so codes are easy to read out at a gate.
const alphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

func randomCode(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return b
}

// NewRef returns an order reference like "BE-7KQ2MX".
func NewRef() string { return "BE-" + string(randomCode(6)) }

// NewTicketCode returns a ticket code like "4JTN-9QKD-2MR7": 60 random bits, unguessable.
func NewTicketCode() string {
	c := randomCode(12)
	return string(c[0:4]) + "-" + string(c[4:8]) + "-" + string(c[8:12])
}
