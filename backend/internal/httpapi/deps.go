package httpapi

// Deps is everything the router needs from outside. One struct instead of a long
// parameter list, so adding the next store (events, orders) is one new line.
type Deps struct {
	DB               Pinger
	Applications     ApplicationStore
	CORSOrigins      []string
	AllowDevIdentity bool // true only on a laptop, until Fayda is connected
}