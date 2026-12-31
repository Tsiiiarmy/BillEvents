package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"
)

const sendTimeout = 20 * time.Second

type smtpEmail struct {
	host, port, user, password string
	from                       *mail.Address
}

func newEmail(host, port, user, password, from string) (*smtpEmail, error) {
	if port == "" {
		port = "587"
	}
	password = strings.ReplaceAll(password, " ", "") // Google shows app passwords with spaces
	if user == "" || password == "" {
		return nil, errors.New("EMAIL_USER and EMAIL_PASSWORD are required when EMAIL_SMTP_HOST is set")
	}
	if from == "" {
		from = "BillEvents <" + user + ">"
	}
	address, err := mail.ParseAddress(from)
	if err != nil {
		return nil, errors.New("EMAIL_FROM must look like: BillEvents <name@example.com>")
	}
	return &smtpEmail{host: host, port: port, user: user, password: password, from: address}, nil
}

// Send delivers one email. body is Email.Encode(), or plain text.
func (e *smtpEmail) Send(ctx context.Context, to, subject, body string) error {
	rcpt, message, err := e.build(to, subject, body, time.Now())
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(e.host, e.port))
	if err != nil {
		return fmt.Errorf("email: connect: %w", err)
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)

	c, err := smtp.NewClient(conn, e.host)
	if err != nil {
		return fmt.Errorf("email: greet: %w", err)
	}
	defer c.Close()
	// No encryption = no password and no message. This never falls back to plain text.
	if err := c.StartTLS(&tls.Config{ServerName: e.host, MinVersion: tls.VersionTLS12}); err != nil {
		return fmt.Errorf("email: encryption: %w", err)
	}
	if err := c.Auth(smtp.PlainAuth("", e.user, e.password, e.host)); err != nil {
		return fmt.Errorf("email: sign in: %w", err)
	}
	if err := c.Mail(e.from.Address); err != nil {
		return fmt.Errorf("email: sender: %w", err)
	}
	if err := c.Rcpt(rcpt); err != nil {
		return fmt.Errorf("email: recipient: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("email: data: %w", err)
	}
	if _, err := w.Write(message); err != nil {
		return fmt.Errorf("email: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("email: refused: %w", err)
	}
	_ = c.Quit() // already accepted; a rude goodbye changes nothing
	return nil
}

// build writes the email in two versions, plain and designed; the mail app picks one.
// A line break in the address or subject could smuggle in extra headers (more
// recipients, for example), so it is refused.
func (e *smtpEmail) build(to, subject, body string, now time.Time) (string, []byte, error) {
	if strings.ContainsAny(to+subject, "\r\n") {
		return "", nil, errors.New("email: line break in address or subject")
	}
	rcpt, err := mail.ParseAddress(to)
	if err != nil {
		return "", nil, errors.New("email: not a valid address")
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return "", nil, err
	}
	content := decodeEmail(subject, body)
	designed, err := content.html()
	if err != nil {
		return "", nil, fmt.Errorf("email: design: %w", err)
	}

	var b bytes.Buffer
	parts := multipart.NewWriter(&b)
	domain := e.from.Address[strings.LastIndex(e.from.Address, "@")+1:]
	for _, h := range [][2]string{
		{"From", e.from.String()},
		{"To", rcpt.Address},
		{"Subject", mime.QEncoding.Encode("utf-8", subject)}, // Amharic is safe
		{"Date", now.Format(time.RFC1123Z)},
		{"Message-ID", "<" + hex.EncodeToString(id) + "@" + domain + ">"},
		{"MIME-Version", "1.0"},
		{"Content-Type", `multipart/alternative; boundary="` + parts.Boundary() + `"`},
	} {
		b.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	b.WriteString("\r\n")

	// The best version goes last: that is the rule for "alternative".
	for _, p := range [][2]string{{"text/plain", content.text()}, {"text/html", designed}} {
		w, err := parts.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {p[0] + "; charset=utf-8"},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return "", nil, err
		}
		q := quotedprintable.NewWriter(w)
		if _, err := q.Write([]byte(p[1])); err != nil {
			return "", nil, err
		}
		if err := q.Close(); err != nil {
			return "", nil, err
		}
	}
	if err := parts.Close(); err != nil {
		return "", nil, err
	}
	return rcpt.Address, b.Bytes(), nil
}
