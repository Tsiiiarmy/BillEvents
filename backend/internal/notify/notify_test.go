package notify

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSMSEthiopia(t *testing.T) {
	var got map[string]string
	answer := `{"sent":true,"id":0}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("KEY") != "k" {
			t.Error("the key was not sent")
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(answer))
	}))
	defer srv.Close()
	s := &smsEthiopia{url: srv.URL, key: "k"}

	if err := s.Send(context.Background(), "+251911234567", "", "ሰላም"); err != nil {
		t.Fatal(err)
	}
	if got["msisdn"] != "251911234567" || got["text"] != "ሰላም" {
		t.Errorf("sent %v", got)
	}
	answer = `{"sent":false}`
	if err := s.Send(context.Background(), "+251911234567", "", "x"); err == nil {
		t.Error("a refused message must be an error")
	}
	if err := s.Send(context.Background(), "+15551234567", "", "x"); !errors.Is(err, ErrBadNumber) {
		t.Errorf("foreign number: err = %v", err)
	}
}

func TestAfroMessageChecksTheAnswer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"acknowledge":"error"}`)) // status 200, but refused
	}))
	defer srv.Close()
	if err := (&afroMessage{url: srv.URL, key: "k"}).Send(context.Background(), "+251911234567", "", "x"); err == nil {
		t.Error("want an error")
	}
}

func TestEmailRefusesSmuggledHeaders(t *testing.T) {
	e, err := newEmail("smtp.example.com", "", "a@example.com", "abcd efgh", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.build("b@example.com", "Hi\r\nBcc: all@example.com", "x", time.Now()); err == nil {
		t.Error("a line break in the subject must be refused")
	}
	to, message, err := e.build("b@example.com", "ሰላም", "Hello", time.Now())
	if err != nil || to != "b@example.com" || !strings.Contains(string(message), "=?utf-8?q?") {
		t.Errorf("to = %q, err = %v, message = %s", to, err, message)
	}
}
