package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"billevents/backend/internal/accounts"
	"billevents/backend/internal/applications/gen"
	"billevents/backend/internal/notify"
	"billevents/backend/internal/orders"
)

// MessageQueue saves messages for sending. *notify.Queue fits.
type MessageQueue interface {
	Has(channel string) bool
	Add(ctx context.Context, m notify.Message) error
}

// Contact is how to reach someone.
type Contact struct{ Email, Phone string }

// Messenger writes the emails and SMS. A nil Messenger does nothing. A message that
// can't be queued is logged; it never makes the request itself fail.
type Messenger struct {
	Queue     MessageQueue
	OwnerOf   func(ctx context.Context, slug string) (Contact, error) // who runs an event
	SiteURL   string                                                  // the customer site
	PortalURL string                                                  // the organizer portal
	Logger    *slog.Logger
}

var ethiopia = time.FixedZone("EAT", 3*60*60)

const signature = "\n\nBillEvents"

func (m *Messenger) add(ctx context.Context, msg notify.Message) {
	if m == nil || msg.To == "" || !m.Queue.Has(msg.Channel) {
		return
	}
	msg.Subject = strings.Join(strings.Fields(msg.Subject), " ") // one line, always
	if msg.Key != "" {
		msg.Key += ":" + msg.Channel
	}
	// Our own deadline: the news still counts if the browser has gone away.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := m.Queue.Add(ctx, msg); err != nil {
		m.Logger.Error("queue message", "kind", msg.Kind, "error", err)
	}
}

func (m *Messenger) email(ctx context.Context, kind, key, to, subject, body string) {
	m.add(ctx, notify.Message{Channel: "email", Kind: kind, Key: key, To: to, Subject: subject, Body: body + signature})
}

func (m *Messenger) sms(ctx context.Context, kind, key, to, body string) {
	m.add(ctx, notify.Message{Channel: "sms", Kind: kind, Key: key, To: to, Body: "BillEvents: " + body})
}

func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n-3])) + "..."
	}
	return s
}

// PasswordReset sends the link by SMS when they asked with a phone number, otherwise
// by email. The secret sits after a #, a part browsers never send to any server.
func (m *Messenger) PasswordReset(ctx context.Context, u accounts.User, token string, byPhone bool) {
	if m == nil {
		return
	}
	link := m.SiteURL + "/reset#" + token
	msg := notify.Message{Kind: "password_reset", GiveUp: accounts.ResetTTL}
	if (byPhone && m.Queue.Has("sms")) || !m.Queue.Has("email") {
		msg.Channel, msg.To = "sms", u.Phone
		msg.Body = "BillEvents: choose a new password within 30 minutes. Not you? Ignore this. " + link
	} else {
		msg.Channel, msg.To, msg.Subject = "email", u.Email, "Choose a new BillEvents password"
		msg.Body = "Hello,\n\nSomeone asked for a new password for your BillEvents account. If it was you, open this link within 30 minutes:\n\n" + link +
			"\n\nIf it wasn't you, ignore this email. Your password has not changed." + signature
	}
	m.add(ctx, msg)
}

// PasswordChanged warns the owner, in case it wasn't them.
func (m *Messenger) PasswordChanged(ctx context.Context, u accounts.User) {
	if m == nil {
		return
	}
	m.email(ctx, "password_changed", "", u.Email, "Your BillEvents password was changed",
		"Hello,\n\nThe password of your BillEvents account was just changed, and other devices were signed out.\n\nIf it wasn't you, choose a new password now: "+m.SiteURL+"/forgot")
}

// ContactChanged goes to the OLD address: that is who must know.
func (m *Messenger) ContactChanged(ctx context.Context, before accounts.User) {
	m.email(ctx, "contact_changed", "", before.Email, "Your BillEvents contact details were changed",
		"Hello,\n\nThe email or phone number of your BillEvents account was just changed.\n\nIf it wasn't you, contact BillEvents support straight away.")
}

func (m *Messenger) ApplicationDecided(ctx context.Context, a gen.OrganizerApplication) {
	if m == nil {
		return
	}
	link := m.PortalURL + "/organizer/status"
	note := ""
	if a.ReviewNote != nil && *a.ReviewNote != "" {
		note = "\n\nMessage from the team:\n" + *a.ReviewNote
	}
	var subject, text, short string
	switch a.Status {
	case "approved":
		subject, short = "You're a verified BillEvents organizer", "your organizer application is approved. You can now create events."
		text = "Good news: your organizer application is approved. You can now create your first event."
	case "changes_required":
		subject, short = "Your organizer application needs changes", "your organizer application needs changes before we can approve it."
		text = "We need a few changes before we can approve your organizer application."
	case "rejected":
		subject, short = "Your organizer application was not approved", "there is a decision on your organizer application."
		text = "We're sorry, your organizer application was not approved this time."
	default:
		return
	}
	key := ""
	if a.ReviewedAt != nil {
		key = fmt.Sprintf("application:%s:%d", a.Ref, a.ReviewedAt.UnixMicro())
	}
	m.email(ctx, "application_decided", key, a.Email, subject, "Hello "+a.FullName+",\n\n"+text+note+"\n\nApplication "+a.Ref+": "+link)
	m.sms(ctx, "application_decided", key, a.Phone, short+" "+link)
}

func (m *Messenger) EventDecided(ctx context.Context, slug, title, status, note string) {
	if m == nil || m.OwnerOf == nil {
		return
	}
	text := map[string]string{
		"approved":         "is approved. Publish it when you're ready to start selling tickets.",
		"changes_required": "needs changes before it can be approved.",
		"rejected":         "was not approved.",
	}[status]
	if text == "" {
		return // other actions, like featuring, are not news for the organizer
	}
	who, err := m.OwnerOf(ctx, slug)
	if err != nil {
		m.Logger.Error("find event owner", "slug", slug, "error", err)
		return
	}
	if note != "" {
		note = "\n\nMessage from the team:\n" + note
	}
	m.email(ctx, "event_decided", "", who.Email, "Your event: "+title,
		"Hello,\n\nYour event \""+title+"\" "+text+note+"\n\nOpen it: "+m.PortalURL+"/organizer/events/"+slug)
}

func (m *Messenger) OrderPaid(ctx context.Context, d orders.Detail) {
	if m == nil {
		return
	}
	o, n := d.Order, len(d.Tickets)
	tickets := fmt.Sprintf("%d tickets", n)
	if n == 1 {
		tickets = "1 ticket"
	}
	total := "Free"
	if o.TotalSantim > 0 {
		total = fmt.Sprintf("%d.%02d birr", o.TotalSantim/100, o.TotalSantim%100)
	}
	starts := d.Event.StartsAt.In(ethiopia)
	link := m.SiteURL + "/account/tickets/" + o.Ref
	key := "order:" + o.Ref
	m.email(ctx, "order_paid", key, o.ContactEmail, "Your tickets for "+d.Event.Title,
		"Hello,\n\nYou have "+tickets+" for "+d.Event.Title+".\n\n"+
			"When: "+starts.Format("Monday 2 January 2006, 15:04")+"\n"+
			"Where: "+d.Event.Venue+", "+d.Event.City+"\n"+
			"Total: "+total+"\nOrder: "+o.Ref+"\n\n"+
			"Open your tickets and show the QR code at the door: "+link)
	m.sms(ctx, "order_paid", key, o.ContactPhone,
		tickets+" for "+shorten(d.Event.Title, 40)+", "+starts.Format("2 Jan 15:04")+". "+link)
}
