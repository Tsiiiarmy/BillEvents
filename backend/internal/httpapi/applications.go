package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"billevents/backend/internal/applications"
	"billevents/backend/internal/applications/gen"
)

// ApplicationStore is what the handlers need. The real *applications.Store fits;
// tests use a fake (same trick as Pinger).
type ApplicationStore interface {
	Create(ctx context.Context, in gen.CreateApplicationParams) (gen.OrganizerApplication, error)
	GetByRef(ctx context.Context, ref string) (gen.OrganizerApplication, error)
	IssueUploadToken(ctx context.Context, id uuid.UUID) (string, error)
}

// No database call may take longer than this (checklist: Timeouts).
const dbTimeout = 5 * time.Second

var (
	refFormat   = regexp.MustCompile(`^APP-[2-9A-HJ-NP-Z]{6}$`)
	phoneFormat = regexp.MustCompile(`^\+251[79][0-9]{8}$`) // Ethiopian mobile (Ethio telecom 9, Safaricom 7)
	last4Format = regexp.MustCompile(`^[0-9]{4}$`)
	// Event kind ids like "festivals" or "concerts_music". TEMPORARY: back to an
	// exact allow-list when the back office Configuration module exists.
	eventKindFormat = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)
)

type applicationHandlers struct {
	store            ApplicationStore
	logger           *slog.Logger
	allowDevIdentity bool
}

// createApplicationRequest is the JSON the organizer app sends.
// No status, ref or timestamps: the server decides those.
type createApplicationRequest struct {
	EventKinds     []string        `json:"eventKinds"`
	OtherKind      string          `json:"otherKind"`
	EventSize      string          `json:"eventSize"`
	Email          string          `json:"email"`
	Phone          string          `json:"phone"`
	OrganizerType  string          `json:"organizerType"`
	OrgName        string          `json:"orgName"`
	MerchantID     string          `json:"merchantId"`
	City           string          `json:"city"`
	Answers        map[string]bool `json:"answers"`
	AgreedAccurate bool            `json:"agreedAccurate"`
	Identity       *devIdentity    `json:"identity"`
}

// devIdentity is TEMPORARY. When Fayda is connected, this block is deleted and
// the server fills these values from its own verified Fayda session.
type devIdentity struct {
	FaydaSub    string `json:"faydaSub"`
	FullName    string `json:"fullName"`
	IDLast4     string `json:"idLast4"`
	DateOfBirth string `json:"dateOfBirth"` // "YYYY-MM-DD", optional
}

// POST /applications
func (h applicationHandlers) create(c *gin.Context) {
	if !h.allowDevIdentity {
		c.JSON(http.StatusNotImplemented, gin.H{"error": "identity verification is not available yet"})
		return
	}

	var req createApplicationRequest
	if !decodeJSON(c, &req) {
		return
	}

	params, fields := req.toParams(time.Now().UTC())
	if len(fields) > 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": fields})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	app, err := h.store.Create(ctx, params)
	if err != nil {
		h.logger.Error("create application", "error", err) // details in OUR logs only
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	view := statusView(app)
	// The secret for uploading this application's documents. Shown ONCE, here.
	// If it can't be made, the application is still saved; uploads just won't work.
	if token, err := h.store.IssueUploadToken(ctx, app.ID); err != nil {
		h.logger.Error("issue upload token", "error", err, "ref", app.Ref)
	} else {
		view["uploadToken"] = token
	}

	c.Header("Location", "/applications/"+app.Ref) // REST convention: where the new thing lives
	c.Header("Cache-Control", "no-store")          // a response holding a secret is never cached
	c.JSON(http.StatusCreated, view)
}

// GET /applications/:ref
func (h applicationHandlers) get(c *gin.Context) {
	ref := strings.ToUpper(c.Param("ref"))
	if !refFormat.MatchString(ref) {
		// Obviously not a ref: answer 404 without bothering the database.
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	app, err := h.store.GetByRef(ctx, ref)
	if errors.Is(err, applications.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if err != nil {
		h.logger.Error("get application", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, statusView(app))
}

// statusView is the PUBLIC view: no name, phone or ID digits. Until accounts exist,
// anyone who knows a ref can call this, so it shows only the status and the
// reviewer's message to the organizer.
func statusView(a gen.OrganizerApplication) gin.H {
	v := gin.H{
		"ref":         a.Ref,
		"status":      a.Status,
		"submittedAt": a.SubmittedAt.UTC().Format(time.RFC3339),
		"updatedAt":   a.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if a.ReviewedAt != nil {
		v["reviewedAt"] = a.ReviewedAt.UTC().Format(time.RFC3339)
	}
	if a.ReviewNote != nil && (a.Status == "changes_required" || a.Status == "rejected") {
		v["reviewNote"] = *a.ReviewNote
	}
	return v
}

// toParams cleans and checks the request. It returns the store input, or a map of
// field → problem. Pure function: no HTTP, no database, so it's easy to test.
func (r createApplicationRequest) toParams(now time.Time) (gen.CreateApplicationParams, map[string]string) {
	errs := map[string]string{}
	fail := func(field, msg string) {
		if errs[field] == "" { // keep the first problem per field
			errs[field] = msg
		}
	}

	// 01 Events
	if len(r.EventKinds) > 20 {
		fail("eventKinds", "too many event kinds")
	}
	kinds := []string{}
	seen := map[string]bool{}
	for _, k := range r.EventKinds {
		k = strings.TrimSpace(k)
		if !eventKindFormat.MatchString(k) {
			fail("eventKinds", "contains an unknown event kind")
			continue
		}
		if !seen[k] { // duplicates are dropped quietly
			seen[k] = true
			kinds = append(kinds, k)
		}
	}
	if len(kinds) == 0 {
		fail("eventKinds", "choose at least one")
	}

	otherKind := strings.TrimSpace(r.OtherKind)
	if !seen[applications.OtherEventKind] {
		otherKind = "" // ignore text for a box that wasn't ticked
	} else if otherKind == "" {
		fail("otherKind", "describe your other kind of event")
	}
	maxLen(fail, "otherKind", otherKind, 100)

	eventSize := strings.TrimSpace(r.EventSize)
	if !applications.EventSizes[eventSize] {
		fail("eventSize", "choose a valid event size")
	}

	// Contact (normalised, so "Abebe@X.com " and "abebe@x.com" are the same person)
	email := strings.ToLower(strings.TrimSpace(r.Email))
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > 254 {
		fail("email", "enter a valid email address")
	}
	phone := normalizePhone(r.Phone)
	if !phoneFormat.MatchString(phone) {
		fail("phone", "enter an Ethiopian mobile number, e.g. 0911 234 567")
	}

	// 03 Organizer
	orgType := strings.TrimSpace(r.OrganizerType)
	if !applications.OrganizerTypes[orgType] {
		fail("organizerType", "choose a valid organizer type")
	}
	orgName := strings.TrimSpace(r.OrgName)
	if applications.NeedsOrgName[orgType] && orgName == "" {
		fail("orgName", "is required for this organizer type")
	}
	maxLen(fail, "orgName", orgName, 200)

	merchantID := strings.TrimSpace(r.MerchantID)
	if orgType == applications.ExistingMerchantType && merchantID == "" {
		fail("merchantId", "is required for existing BillPay merchants")
	}
	maxLen(fail, "merchantId", merchantID, 50)

	city := strings.TrimSpace(r.City)
	if city == "" {
		fail("city", "is required")
	}
	maxLen(fail, "city", city, 100)

	if r.Answers == nil {
		r.Answers = map[string]bool{} // JSON null would slip past the NOT NULL rule
	}
	if len(r.Answers) > 30 {
		fail("answers", "too many answers")
	}
	for k := range r.Answers {
		if k == "" || len(k) > 40 {
			fail("answers", "contains an invalid question key")
		}
	}

	// 04 Agreement
	if !r.AgreedAccurate {
		fail("agreedAccurate", "you must confirm the information is accurate")
	}

	// 02 Identity (TEMPORARY, see devIdentity)
	var dob *time.Time
	if r.Identity == nil {
		fail("identity", "is required")
	} else {
		dob = checkIdentity(r.Identity, now, fail)
	}

	if len(errs) > 0 {
		return gen.CreateApplicationParams{}, errs
	}

	answers, _ := json.Marshal(r.Answers) // a map[string]bool can't fail to marshal

	return gen.CreateApplicationParams{
		// Ref is left empty on purpose: only the store makes refs.
		EventKinds:       kinds,
		OtherKind:        optional(otherKind),
		EventSize:        eventSize,
		Email:            email,
		FaydaSub:         r.Identity.FaydaSub,
		FullName:         r.Identity.FullName,
		Phone:            phone,
		DateOfBirth:      dob,
		IDLast4:          r.Identity.IDLast4,
		FaydaVerifiedAt:  now, // set by the SERVER, never the browser
		OrganizerType:    orgType,
		OrgName:          optional(orgName),
		MerchantID:       optional(merchantID),
		City:             city,
		Answers:          answers,
		AgreedAccurateAt: now,
	}, nil
}

func checkIdentity(id *devIdentity, now time.Time, fail func(field, msg string)) *time.Time {
	id.FaydaSub = strings.TrimSpace(id.FaydaSub)
	id.FullName = strings.TrimSpace(id.FullName)

	if id.FaydaSub == "" {
		fail("identity.faydaSub", "is required")
	}
	maxLen(fail, "identity.faydaSub", id.FaydaSub, 100)
	if id.FullName == "" {
		fail("identity.fullName", "is required")
	}
	maxLen(fail, "identity.fullName", id.FullName, 120)
	if !last4Format.MatchString(id.IDLast4) {
		fail("identity.idLast4", "must be exactly 4 digits")
	}

	if id.DateOfBirth == "" {
		return nil
	}
	d, err := time.Parse("2006-01-02", id.DateOfBirth)
	if err != nil || !d.Before(now) {
		fail("identity.dateOfBirth", "must be a past date like 1995-03-14")
		return nil
	}
	return &d
}

// normalizePhone accepts "0911 234 567", "251911234567" or "+251911234567".
func normalizePhone(s string) string {
	s = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(strings.TrimSpace(s))
	switch {
	case strings.HasPrefix(s, "0") && len(s) == 10:
		return "+251" + s[1:]
	case strings.HasPrefix(s, "251") && len(s) == 12:
		return "+" + s
	}
	return s
}

// maxLen counts CHARACTERS, not bytes, so Amharic names aren't cut short.
func maxLen(fail func(field, msg string), field, v string, n int) {
	if utf8.RuneCountInString(v) > n {
		fail(field, fmt.Sprintf("must be at most %d characters", n))
	}
}

// optional turns "" into nil (NULL in the database).
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}