// Command notify sends one test message: go run ./cmd/notify email|sms <address or +251 number>
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/joho/godotenv"

	"billevents/backend/internal/notify"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "failed:", err)
		os.Exit(1)
	}
	fmt.Println("accepted for delivery")
}

func run() error {
	if len(os.Args) != 3 {
		return fmt.Errorf("usage: go run ./cmd/notify email|sms <address or +251 number>")
	}
	_ = godotenv.Load()
	email, sms, err := notify.Load(os.Getenv)
	if err != nil {
		return err
	}
	sender := map[string]notify.Sender{"email": email, "sms": sms}[os.Args[1]]
	if sender == nil {
		return fmt.Errorf("%q is unknown or not set up in .env", os.Args[1])
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	return sender.Send(ctx, os.Args[2], "BillEvents test", "Hello from BillEvents. This is a test message.")
}
