// Package notify sends email and SMS.
package notify

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Sender delivers one message. SMS ignores the subject.
type Sender interface {
	Send(ctx context.Context, to, subject, text string) error
}

// Load builds the senders from the settings. A nil sender means "switched off".
func Load(getenv func(string) string) (email, sms Sender, err error) {
	if host := getenv("EMAIL_SMTP_HOST"); host != "" {
		e, err := newEmail(host, getenv("EMAIL_SMTP_PORT"), getenv("EMAIL_USER"), getenv("EMAIL_PASSWORD"), getenv("EMAIL_FROM"))
		if err != nil {
			return nil, nil, err
		}
		email = e
	}

	provider, key := strings.ToLower(getenv("SMS_PROVIDER")), getenv("SMS_API_KEY")
	if provider != "" && key == "" {
		return nil, nil, errors.New("SMS_API_KEY is required when SMS_PROVIDER is set")
	}
	switch provider {
	case "":
	case "smsethiopia":
		sms = &smsEthiopia{url: "https://smsethiopia.com/api/sms/send", key: key}
	case "afromessage":
		sms = &afroMessage{url: "https://api.afromessage.com/api/send", key: key, sender: getenv("SMS_SENDER")}
	default:
		return nil, nil, fmt.Errorf("SMS_PROVIDER %q is unknown: use smsethiopia or afromessage", provider)
	}
	return email, sms, nil
}
