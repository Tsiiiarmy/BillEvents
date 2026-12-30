package ratelimit

import (
	"testing"
	"time"
)

func TestBucketEmptiesThenRefills(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	l := New(60, 3) // 3 at once, then one per second
	l.now = func() time.Time { return now }

	for i := 1; i <= 3; i++ {
		if !l.Allow("abebe") {
			t.Fatalf("attempt %d should be allowed", i)
		}
	}
	if l.Allow("abebe") {
		t.Fatal("the 4th attempt in the same instant must be refused")
	}
	if !l.Allow("sara") {
		t.Error("one person's empty bucket must not affect another person")
	}

	now = now.Add(2 * time.Second) // two tokens drip back in
	if !l.Allow("abebe") || !l.Allow("abebe") {
		t.Error("two attempts should be allowed after two seconds")
	}
	if l.Allow("abebe") {
		t.Error("and then the bucket is empty again")
	}
}
