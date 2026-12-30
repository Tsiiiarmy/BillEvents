package applications

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"billevents/backend/internal/applications/gen"
)

var (
	// ErrAlreadyApplied: this account has an application that is pending, needs changes, or is approved.
	ErrAlreadyApplied = errors.New("this account already has an application")
	// ErrNotResubmittable: only an application waiting for changes can be resubmitted.
	ErrNotResubmittable = errors.New("application is not waiting for changes")
)

// LatestFor returns the account's most recent application, or ErrNotFound.
func (s *Store) LatestFor(ctx context.Context, userID uuid.UUID) (gen.OrganizerApplication, error) {
	app, err := s.q.GetLatestApplicationForUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return gen.OrganizerApplication{}, ErrNotFound
	}
	if err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("latest application: %w", err)
	}
	return app, nil
}

// CreateFor saves a new application owned by this account.
// One application at a time: a rejected one may be followed by a new one, nothing else may.
func (s *Store) CreateFor(ctx context.Context, userID uuid.UUID, in gen.CreateApplicationParams) (gen.OrganizerApplication, error) {
	if len(in.Answers) == 0 {
		in.Answers = []byte("{}")
	}
	for attempt := 0; attempt < maxRefAttempts; attempt++ {
		in.Ref = s.newRef()
		app, err := s.createFor(ctx, userID, in)
		if isUniqueViolation(err, "organizer_applications_ref_key") {
			continue // that ref is taken (very rare). The failed transaction is gone; start a fresh one.
		}
		return app, err
	}
	return gen.OrganizerApplication{}, errors.New("create application: could not make a unique ref")
}

func (s *Store) createFor(ctx context.Context, userID uuid.UUID, in gen.CreateApplicationParams) (gen.OrganizerApplication, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("create application: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	// From here, a second submission from the same account waits until we finish.
	if _, err := q.LockUserRow(ctx, userID); err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("create application: lock account: %w", err)
	}
	latest, err := q.GetLatestApplicationForUser(ctx, userID)
	if err == nil && latest.Status != "rejected" {
		return gen.OrganizerApplication{}, ErrAlreadyApplied
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return gen.OrganizerApplication{}, fmt.Errorf("create application: check existing: %w", err)
	}

	app, err := q.CreateApplication(ctx, in)
	if err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("create application: %w", err)
	}
	if err := q.SetApplicationOwner(ctx, gen.SetApplicationOwnerParams{ApplicationID: app.ID, UserID: userID}); err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("create application: owner: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("create application: commit: %w", err)
	}
	return app, nil
}

// Resubmit updates the SAME application after staff asked for changes, and puts it
// back in the review queue. The move is written to the audit trail.
func (s *Store) Resubmit(ctx context.Context, userID uuid.UUID, in gen.CreateApplicationParams, actor string) (gen.OrganizerApplication, error) {
	if len(in.Answers) == 0 {
		in.Answers = []byte("{}")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("resubmit: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	if _, err := q.LockUserRow(ctx, userID); err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("resubmit: lock account: %w", err)
	}
	latest, err := q.GetLatestApplicationForUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return gen.OrganizerApplication{}, ErrNotFound
	}
	if err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("resubmit: find: %w", err)
	}

	app, err := q.ResubmitApplication(ctx, gen.ResubmitApplicationParams{
		ID: latest.ID, EventKinds: in.EventKinds, OtherKind: in.OtherKind, EventSize: in.EventSize,
		Email: in.Email, Phone: in.Phone, OrganizerType: in.OrganizerType, OrgName: in.OrgName,
		MerchantID: in.MerchantID, City: in.City, Answers: in.Answers, AgreedAccurateAt: in.AgreedAccurateAt,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return gen.OrganizerApplication{}, ErrNotResubmittable
	}
	if err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("resubmit: update: %w", err)
	}
	if err := q.InsertApplicationReview(ctx, gen.InsertApplicationReviewParams{
		ApplicationID: app.ID, FromStatus: "changes_required", ToStatus: "pending", Reviewer: actor,
	}); err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("resubmit: audit: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("resubmit: commit: %w", err)
	}
	return app, nil
}

// AddDocumentFor records a document on one of the account's OWN applications.
// A second upload of the same type replaces the first; the replaced file's key is returned.
func (s *Store) AddDocumentFor(ctx context.Context, userID uuid.UUID, ref string, d NewDocument) (gen.InsertApplicationDocumentRow, string, error) {
	none := gen.InsertApplicationDocumentRow{}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return none, "", fmt.Errorf("add document: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	app, err := q.GetOwnedApplicationForUpload(ctx, gen.GetOwnedApplicationForUploadParams{Ref: ref, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return none, "", ErrNotFound // not there, or not yours: the same answer
	}
	if err != nil {
		return none, "", fmt.Errorf("add document: lock: %w", err)
	}
	if app.Status != "pending" && app.Status != "changes_required" {
		return none, "", ErrClosed
	}

	replaced, err := q.DeleteApplicationDocument(ctx, gen.DeleteApplicationDocumentParams{ApplicationID: app.ID, DocType: d.DocType})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return none, "", fmt.Errorf("add document: replace: %w", err)
	}
	row, err := q.InsertApplicationDocument(ctx, gen.InsertApplicationDocumentParams{
		ApplicationID: app.ID, DocType: d.DocType, FileName: d.FileName,
		ContentType: d.ContentType, SizeBytes: d.SizeBytes, StorageKey: d.StorageKey,
	})
	if err != nil {
		return none, "", fmt.Errorf("add document: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return none, "", fmt.Errorf("add document: commit: %w", err)
	}
	return row, replaced, nil
}
