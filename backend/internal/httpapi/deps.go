package httpapi

import "billevents/backend/internal/orders"

// Deps is everything the router needs from outside.
// A nil store means "this feature is switched off": its routes are not added.
type Deps struct {
	DB               Pinger
	Accounts         AccountService // also guards every /orders, /organizer and /staff route
	StaffUsers       StaffUserStore
	StaffAdmin       StaffAdminStore
	OrganizerApps    OrganizerAppStore
	Documents        DocumentStore
	Staff            StaffStore
	Events           EventStore
	StaffEvents      StaffEventStore
	EventAudit       EventAuditStore
	OrganizerEvents  OrganizerEventStore
	Orders           OrderStore
	Gate             GateStore
	StaffOrders      StaffOrderStore
	Tickets          *orders.Signer // signs and checks ticket QR codes
	Identity         *IdentityDeps  // Fayda sign-in. nil = off
	Resets           ResetService   // password links; works only together with Messages
	Messages         *Messenger     // email and SMS. nil = off
	Media            MediaStore     // PUBLIC files: event photos, served at /media
	Private          MediaStore     // PRIVATE files: KYC documents, staff only
	CORSOrigins      []string
	SecureCookies    bool // true in production: session cookies travel over HTTPS only
	AllowMockPayment bool // true only on a laptop, until BillPay is connected
}
