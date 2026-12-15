package actors

import (
	"fmt"
	"time"
	_ "time/tzdata"
)

// Actor represents an immutable authenticated tenant administrator.
type Actor struct {
	Email      string         `json:"email"`
	Name       string         `json:"name"`
	TenantID   string         `json:"tenantId"`
	TenantName string         `json:"tenantName"`
	Timezone   string         `json:"timezone"`
	Token      string         `json:"token"`
	Location   *time.Location `json:"-"`
}

var (
	allActors []Actor
	byToken   map[string]Actor
	byTenant  map[string]Actor
)

func init() {
	sydneyLoc, err := time.LoadLocation("Australia/Sydney")
	if err != nil {
		panic(fmt.Sprintf("failed to load Australia/Sydney timezone: %v", err))
	}
	perthLoc, err := time.LoadLocation("Australia/Perth")
	if err != nil {
		panic(fmt.Sprintf("failed to load Australia/Perth timezone: %v", err))
	}

	allActors = []Actor{
		{
			Email:      "alice@east.test",
			Name:       "Alice (East)",
			TenantID:   "east",
			TenantName: "East",
			Timezone:   "Australia/Sydney",
			Token:      "east-alice-token",
			Location:   sydneyLoc,
		},
		{
			Email:      "bob@west.test",
			Name:       "Bob (West)",
			TenantID:   "west",
			TenantName: "West",
			Timezone:   "Australia/Perth",
			Token:      "west-bob-token",
			Location:   perthLoc,
		},
	}

	byToken = make(map[string]Actor, len(allActors))
	byTenant = make(map[string]Actor, len(allActors))
	for _, a := range allActors {
		byToken[a.Token] = a
		byTenant[a.TenantID] = a
	}
}

// All returns a copy of all seeded actors.
func All() []Actor {
	out := make([]Actor, len(allActors))
	copy(out, allActors)
	return out
}

// LookupByToken resolves an X-Actor-Token to its immutable Actor.
func LookupByToken(token string) (Actor, bool) {
	a, ok := byToken[token]
	return a, ok
}

// LookupByTenant resolves a tenant ID to its seeded Actor.
func LookupByTenant(tenantID string) (Actor, bool) {
	a, ok := byTenant[tenantID]
	return a, ok
}

// FormatLocalDate formats a UTC timestamp into YYYY-MM-DD in the tenant's IANA timezone.
func FormatLocalDate(t time.Time, loc *time.Location) string {
	return t.UTC().In(loc).Format("2006-01-02")
}

// FormatLocalDateTime formats a UTC timestamp into YYYY-MM-DD HH:mm in the tenant's IANA timezone.
func FormatLocalDateTime(t time.Time, loc *time.Location) string {
	return t.UTC().In(loc).Format("2006-01-02 15:04")
}

// FormatUTC formats a timestamp as canonical UTC RFC3339 (e.g. 2026-01-10T13:30:00Z).
func FormatUTC(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
