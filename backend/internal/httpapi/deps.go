package httpapi

// Deps is everything the router needs from outside.
type Deps struct {
	DB               Pinger
	Applications     ApplicationStore
	Staff            StaffStore
	Events 		     EventStore	
	StaffEvents      StaffEventStore
	OrganizerEvents  OrganizerEventStore
	Media            MediaStore // nil = uploads and /media switched off
	StaffKey         string // empty = staff routes switched off
	CORSOrigins      []string
	AllowDevIdentity bool // true only on a laptop, until Fayda is connected
}