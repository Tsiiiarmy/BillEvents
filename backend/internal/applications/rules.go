package applications

// Allowed values for the application form.
// They MUST match the organizer app's data/organizer.js (ORGANIZER_CONFIG).
// Compliance changes them, so they live in Go, not in database constraints.
// Later the back office "Configuration" module will move them into the database.

const (
	OtherEventKind       = "other"
	ExistingMerchantType = "billpay_merchant"
)

var (
	OrganizerTypes = setOf("individual", "sole_proprietor", "company", "ngo", "government", ExistingMerchantType)
	NeedsOrgName   = setOf("sole_proprietor", "company", "ngo", "government")
	EventSizes     = setOf("small", "medium", "large", "xlarge")
	// EventKinds     = setOf("music", "festivals", "conferences", "sports", "arts", "community", OtherEventKind)
)

// setOf turns a list into a quick "is it allowed?" lookup.
func setOf(values ...string) map[string]bool {
	m := make(map[string]bool, len(values))
	for _, v := range values {
		m[v] = true
	}
	return m
}
