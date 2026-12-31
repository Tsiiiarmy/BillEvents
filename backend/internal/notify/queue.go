package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Message is one email or SMS waiting to be sent.
type Message struct {
	Channel string // "email" or "sms"
	To      string
	Subject string
	Body    string
	Kind    string
	Key     string        // the same key is never queued twice; "" = no check
	GiveUp  time.Duration // stop trying after this long; 0 = only the retry limit
}

// How long to wait after each failure. After the last one, we give up.
var retryDelays = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 4 * time.Hour}

// Queue keeps messages in the database until they are sent, so a provider that is
// down never slows a request or loses a message.
type Queue struct {
	db      *pgxpool.Pool
	senders map[string]Sender
	logger  *slog.Logger
	wake    chan struct{}
}

func NewQueue(db *pgxpool.Pool, email, sms Sender, logger *slog.Logger) *Queue {
	q := &Queue{db: db, senders: map[string]Sender{}, logger: logger, wake: make(chan struct{}, 1)}
	if email != nil {
		q.senders["email"] = email
	}
	if sms != nil {
		q.senders["sms"] = sms
	}
	return q
}

// Has reports whether a channel is switched on.
func (q *Queue) Has(channel string) bool { return q.senders[channel] != nil }

// Add saves a message and wakes the sender.
func (q *Queue) Add(ctx context.Context, m Message) error {
	var key *string
	if m.Key != "" {
		key = &m.Key
	}
	var giveUp *time.Time
	if m.GiveUp > 0 {
		t := time.Now().Add(m.GiveUp)
		giveUp = &t
	}
	_, err := q.db.Exec(ctx, `
		INSERT INTO outbox (channel, recipient, subject, body, kind, dedupe_key, give_up_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (dedupe_key) DO NOTHING`,
		m.Channel, m.To, m.Subject, m.Body, m.Kind, key, giveUp)
	if err != nil {
		return fmt.Errorf("queue message: %w", err)
	}
	select {
	case q.wake <- struct{}{}:
	default: // already awake
	}
	return nil
}

// Run sends waiting messages until ctx ends. Safe on several servers at once.
func (q *Queue) Run(ctx context.Context) {
	if q == nil {
		return
	}
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	var cleaned time.Time
	for {
		for ctx.Err() == nil {
			found, err := q.step(ctx)
			if err != nil && ctx.Err() == nil {
				q.logger.Error("message queue", "error", err)
			}
			if err != nil || !found {
				break
			}
		}
		if time.Since(cleaned) > time.Hour { // don't keep people's addresses for ever
			cleaned = time.Now()
			if _, err := q.db.Exec(ctx, `DELETE FROM outbox WHERE status <> 'waiting' AND created_at < now() - interval '30 days'`); err != nil && ctx.Err() == nil {
				q.logger.Error("clean message queue", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-q.wake:
		}
	}
}

// step claims one due message and sends it. The claim lasts two minutes: if we crash
// halfway, it is tried again. That can, rarely, send one twice, but never loses one.
func (q *Queue) step(ctx context.Context) (bool, error) {
	var (
		id                               int64
		channel, to, subject, body, kind string
		attempts                         int
		giveUp                           *time.Time
	)
	err := q.db.QueryRow(ctx, `
		UPDATE outbox SET attempts = attempts + 1, next_try_at = now() + interval '2 minutes'
		WHERE id = (SELECT id FROM outbox WHERE status = 'waiting' AND next_try_at <= now()
		            ORDER BY next_try_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id, channel, recipient, subject, coalesce(body, ''), kind, attempts, give_up_at`).
		Scan(&id, &channel, &to, &subject, &body, &kind, &attempts, &giveUp)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("claim message: %w", err)
	}

	sendErr := errors.New("this channel is switched off")
	if giveUp != nil && time.Now().After(*giveUp) {
		sendErr = errors.New("too late to be useful")
	} else if s := q.senders[channel]; s != nil {
		sending, cancel := context.WithTimeout(ctx, 30*time.Second)
		sendErr = s.Send(sending, to, subject, body)
		cancel()
	}

	// Record the result even if the server is being stopped right now.
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	if sendErr == nil {
		_, err = q.db.Exec(save, `UPDATE outbox SET status = 'sent', sent_at = now(), body = NULL, last_error = NULL WHERE id = $1`, id)
		q.logger.Info("message sent", "id", id, "kind", kind, "channel", channel)
		return true, err
	}
	reason := sendErr.Error()
	if len(reason) > 300 {
		reason = reason[:300]
	}
	expired := giveUp != nil && time.Now().After(*giveUp)
	if attempts > len(retryDelays) || expired || errors.Is(sendErr, ErrBadNumber) || q.senders[channel] == nil {
		_, err = q.db.Exec(save, `UPDATE outbox SET status = 'failed', body = NULL, last_error = $2 WHERE id = $1`, id, reason)
		q.logger.Error("message given up (reason in outbox.last_error)", "id", id, "kind", kind, "channel", channel)
		return true, err
	}
	_, err = q.db.Exec(save, `UPDATE outbox SET next_try_at = now() + make_interval(secs => $2), last_error = $3 WHERE id = $1`,
		id, retryDelays[attempts-1].Seconds(), reason)
	q.logger.Warn("message not sent, will retry (reason in outbox.last_error)", "id", id, "kind", kind, "channel", channel, "attempt", attempts)
	return true, err
}
