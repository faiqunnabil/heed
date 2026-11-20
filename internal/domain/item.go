// Package domain contains the core business types of ubot.
//
// It depends on nothing but the standard library so that every other layer
// can import it without creating cycles.
package domain

import (
	"errors"
	"time"
)

// ErrNotFound is returned by repositories when a record does not exist.
var ErrNotFound = errors.New("not found")

// Source identifies where an Item comes from.
type Source string

const (
	// SourceBrone is the Moodle based e-learning site (brone.ub.ac.id).
	SourceBrone Source = "brone"
)

// Status is the lifecycle state of an Item.
type Status string

const (
	// StatusOpen items are still relevant and eligible for reminders.
	StatusOpen Status = "open"
	// StatusDone items were completed by the user.
	StatusDone Status = "done"
	// StatusDismissed items were explicitly muted by the user.
	StatusDismissed Status = "dismissed"
	// StatusRemoved items disappeared from their source before the deadline.
	StatusRemoved Status = "removed"
)

// Valid reports whether s is a known status.
func (s Status) Valid() bool {
	switch s {
	case StatusOpen, StatusDone, StatusDismissed, StatusRemoved:
		return true
	}
	return false
}

// Item is something with a deadline that the user should be reminded about,
// for example an assignment on Brone.
type Item struct {
	ID           int64
	Source       Source
	ExternalID   string // stable identifier inside the source (e.g. iCal UID)
	Title        string
	Course       string
	URL          string
	Description  string
	DueAt        time.Time
	Status       Status
	SnoozedUntil time.Time // zero value means "not snoozed"
	FirstSeenAt  time.Time
	UpdatedAt    time.Time
}

// Active reports whether the item can still trigger reminders.
func (i Item) Active() bool { return i.Status == StatusOpen }

// Snoozed reports whether reminders are currently suppressed by the user.
func (i Item) Snoozed(now time.Time) bool { return i.SnoozedUntil.After(now) }

// SameContent reports whether the descriptive fields supplied by the source
// are equal. The deadline is intentionally excluded because a changed
// deadline has extra consequences (reminders must be re-armed).
func (i Item) SameContent(o Item) bool {
	return i.Title == o.Title &&
		i.Course == o.Course &&
		i.URL == o.URL &&
		i.Description == o.Description
}
