package httpapi

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"billevents/backend/internal/events"
	evgen "billevents/backend/internal/events/gen"
	"billevents/backend/internal/storage"
)

type fakeOrganizerEvents struct {
	created *events.Draft
	owner   uuid.UUID
}

func (f *fakeOrganizerEvents) CreateDraft(_ context.Context, owner uuid.UUID, d events.Draft) (evgen.Event, error) {
	f.created, f.owner = &d, owner
	return evgen.Event{Slug: "my-event-7kq2", Status: "draft"}, nil
}
func (f *fakeOrganizerEvents) UpdateDraft(context.Context, uuid.UUID, string, events.Draft) (evgen.Event, error) {
	return evgen.Event{}, nil
}
func (f *fakeOrganizerEvents) ListOwned(context.Context, uuid.UUID) ([]evgen.ListOwnedEventsRow, error) {
	return []evgen.ListOwnedEventsRow{}, nil
}
func (f *fakeOrganizerEvents) GetOwned(context.Context, uuid.UUID, string) (events.StaffDetail, error) {
	return events.StaffDetail{}, events.ErrNotFound
}
func (f *fakeOrganizerEvents) OrganizerAct(context.Context, uuid.UUID, string, string, string) (evgen.Event, error) {
	return evgen.Event{}, events.ErrNotAllowed
}
func (f *fakeOrganizerEvents) AddImage(_ context.Context, _ uuid.UUID, _ string, img events.NewImage) (evgen.InsertEventImageRow, error) {
	return evgen.InsertEventImageRow{ID: uuid.New(), StorageKey: img.StorageKey}, nil
}
func (f *fakeOrganizerEvents) RemoveImage(context.Context, uuid.UUID, string, uuid.UUID) (string, error) {
	return "", events.ErrNotFound
}

func eventToolDeps(f *fakeOrganizerEvents) Deps {
	d := organizerDeps(&fakeOrganizerApps{})
	d.OrganizerEvents = f
	return d
}

func TestOrganizerCreateEvent(t *testing.T) {
	good := map[string]any{
		"title": "Lalibela Night Market", "category": "food_drink", "venue": "Town Square", "city": "Lalibela",
		"description": "Street food from twenty local cooks, live music after sunset, and craft stalls for the whole family.",
		"startsAt":    time.Now().Add(72 * time.Hour).Format(time.RFC3339),
		"minAge":      18,
		"videoLink":   "https://www.youtube.com/watch?v=abc123",
		"tickets":     []map[string]any{{"name": "Regular", "priceSantim": 20000, "quantity": 150}},
	}
	past := map[string]any{}
	for k, v := range good {
		past[k] = v
	}
	past["startsAt"] = "2020-01-01T10:00:00Z"

	cases := []struct {
		name   string
		ticket string
		body   map[string]any
		want   int
	}{
		{"an approved organizer", "organizer-ticket", good, http.StatusCreated},
		{"not signed in", "", good, http.StatusUnauthorized},
		{"an account that never applied", "customer-ticket", good, http.StatusForbidden},
		{"an applicant who isn't approved yet", "applicant-ticket", good, http.StatusForbidden},
		{"date in the past", "organizer-ticket", past, http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeOrganizerEvents{}
			rec := serve(t, eventToolDeps(f), jsonReq(t, http.MethodPost, "/organizer/events", tc.ticket, tc.body))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body)
			}
			if (f.created != nil) != (tc.want == http.StatusCreated) {
				t.Errorf("reached the store = %v", f.created != nil)
			}
			if f.created != nil && f.owner != approvedAppID {
				t.Errorf("owner = %v: the event must belong to the account's approved application", f.owner)
			}
		})
	}
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestOrganizerPhotoUpload(t *testing.T) {
	cases := []struct {
		name string
		file string
		data []byte
		want int
	}{
		{"a real photo", "cover.png", pngBytes(t, 800, 400), http.StatusCreated},
		{"a script named like a photo", "cover.png", []byte("<script>alert('hi')</script>"), http.StatusUnsupportedMediaType},
		{"a photo that is too small", "tiny.png", pngBytes(t, 50, 50), http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			media, err := storage.NewLocal(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			deps := eventToolDeps(&fakeOrganizerEvents{})
			deps.Media = media

			var body bytes.Buffer
			mw := multipart.NewWriter(&body)
			fw, _ := mw.CreateFormFile("file", tc.file)
			fw.Write(tc.data)
			mw.Close()

			req := httptest.NewRequest(http.MethodPost, "/organizer/events/my-event-7kq2/images", &body)
			req.Header.Set("Content-Type", mw.FormDataContentType())
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "organizer-ticket"})

			rec := serve(t, deps, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body)
			}
		})
	}
}
