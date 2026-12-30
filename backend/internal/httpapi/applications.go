package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	"billevents/backend/internal/fayda"
)

// ApplicationStore is the old public store. No route uses it; it only fills Deps.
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
	// Event kind ids like "festivals" or "concerts_music". TEMPORARY: back to an
	// exact allow-list when the back office Configuration module exists.
	eventKindFormat = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)
)

// createApplicationRequest is the JSON the organizer app sends.
// No status, ref, timestamps or IDENTITY: the server decides those. Because unknown
// fields are refused, a browser that sends an identity gets a 400.
type createApplicationRequest struct {
	EventKinds     []string        `json:"eventKinds"`
	OtherKind      string          `json:"otherKind"`
	EventSize      string          `json:"eventSize"`
	Email          string          `json:"email"`
	Phone          string          `json:"phone"` // used only when Fayda gave no usable number
	OrganizerType  string          `json:"organizerType"`
	OrgName        string          `json:"orgName"`
	MerchantID     string          `json:"merchantId"`
	City           string          `json:"city"`
	Answers        map[string]bool `json:"answers"`
	AgreedAccurate bool            `json:"agreedAccurate"`
}

// verifiedPerson loads what Fayda said about the signed-in account. If there is
// nothing, it answers the request itself and returns false.
func (h organizerAppHandlers) verifiedPerson(c *gin.Context) (fayda.Verified, bool) {
	me, _ := currentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	who, err := h.identity.Get(ctx, me.ID)
	if errors.Is(err, fayda.ErrNotVerified) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"error": "validation failed", "fields": gin.H{"identity": "verify your identity with Fayda first"},
		})
		return fayda.Verified{}, false
	}
	if err != nil {
		h.fail(c, "read identity", err)
		return fayda.Verified{}, false
	}
	return who, true
}

// contactPhone is Fayda's number in our format, or "" when it gave none we can use.
func contactPhone(who fayda.Verified) string {
	if who.Phone == nil {
		return ""
	}
	p := normalizePhone(*who.Phone)
	if len(p) == 9 { // "911234567", without the leading 0
		p = "+251" + p
	}
	if !phoneFormat.MatchString(p) {
		return ""
	}
	return p
}

// statusView is the part of an application that holds no personal details.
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

// toParams cleans and checks the form, and adds the person Fayda verified. It returns
// the store input, or a map of field → problem. Pure function: easy to test.
func (r createApplicationRequest) toParams(now time.Time, who fayda.Verified) (gen.CreateApplicationParams, map[string]string) {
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

	// 02 Contact (normalised, so "Abebe@X.com " and "abebe@x.com" are the same person)
	email := strings.ToLower(strings.TrimSpace(r.Email))
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > 254 {
		fail("email", "enter a valid email address")
	}
	phone := contactPhone(who) // Fayda's number wins; the typed one is only a fallback
	if phone == "" {
		phone = normalizePhone(r.Phone)
	}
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

	if len(errs) > 0 {
		return gen.CreateApplicationParams{}, errs
	}

	answers, _ := json.Marshal(r.Answers) // a map[string]bool can't fail to marshal

	return gen.CreateApplicationParams{
		// Ref is left empty on purpose: only the store makes refs.
		// IDLast4 is left empty too: Fayda does not share the ID number.
		EventKinds:       kinds,
		OtherKind:        optional(otherKind),
		EventSize:        eventSize,
		Email:            email,
		FaydaSub:         who.Sub,
		FullName:         who.FullName,
		Phone:            phone,
		DateOfBirth:      who.Birthdate,
		FaydaVerifiedAt:  who.VerifiedAt,
		OrganizerType:    orgType,
		OrgName:          optional(orgName),
		MerchantID:       optional(merchantID),
		City:             city,
		Answers:          answers,
		AgreedAccurateAt: now,
	}, nil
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
