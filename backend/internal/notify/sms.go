package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"
)

var (
	ethiopianMobile = regexp.MustCompile(`^\+251[79][0-9]{8}$`)
	smsHTTP         = &http.Client{Timeout: 15 * time.Second}
)

// ErrBadNumber: not an Ethiopian mobile number in the form +2519... or +2517...
var ErrBadNumber = errors.New("sms: not an Ethiopian mobile number")

type smsEthiopia struct{ url, key string }

func (s *smsEthiopia) Send(ctx context.Context, to, _, text string) error {
	if !ethiopianMobile.MatchString(to) {
		return ErrBadNumber
	}
	var reply struct {
		Sent bool `json:"sent"`
	}
	// This provider wants the number without the plus sign.
	err := postJSON(ctx, s.url, map[string]string{"KEY": s.key}, map[string]string{"msisdn": to[1:], "text": text}, &reply)
	if err != nil {
		return err
	}
	if !reply.Sent {
		return errors.New("sms: the provider did not accept the message")
	}
	return nil
}

type afroMessage struct{ url, key, sender string }

func (s *afroMessage) Send(ctx context.Context, to, _, text string) error {
	if !ethiopianMobile.MatchString(to) {
		return ErrBadNumber
	}
	body := map[string]string{"to": to, "message": text}
	if s.sender != "" {
		body["sender"] = s.sender
	}
	var reply struct {
		Acknowledge string `json:"acknowledge"`
	}
	if err := postJSON(ctx, s.url, map[string]string{"Authorization": "Bearer " + s.key}, body, &reply); err != nil {
		return err
	}
	if reply.Acknowledge != "success" { // can be "error" even when the status is 200
		return errors.New("sms: the provider did not accept the message")
	}
	return nil
}

func postJSON(ctx context.Context, url string, headers, body map[string]string, reply any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := smsHTTP.Do(req)
	if err != nil {
		return fmt.Errorf("sms: request: %w", err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		return fmt.Errorf("sms: read: %w", err)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("sms: the provider answered %d: %.200s", res.StatusCode, data)
	}
	if err := json.Unmarshal(data, reply); err != nil {
		return errors.New("sms: the provider's answer was not JSON")
	}
	return nil
}
