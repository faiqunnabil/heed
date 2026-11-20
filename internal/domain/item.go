package domain

import (
	"errors"
	"time"
)

var ErrNotFound = errors.New("not found")

type Source string

const (
	SourceBrone Source = "brone"
)

type Status string

const (
	StatusOpen      Status = "open"
	StatusDone      Status = "done"
	StatusDismissed Status = "dismissed"
	StatusRemoved   Status = "removed"
)

func (s Status) Valid() bool {
	switch s {
	case StatusOpen, StatusDone, StatusDismissed, StatusRemoved:
		return true
	}
	return false
}

type Item struct {
	ID           int64
	Source       Source
	ExternalID   string
	Title        string
	Course       string
	URL          string
	Description  string
	DueAt        time.Time
	Status       Status
	SnoozedUntil time.Time
	FirstSeenAt  time.Time
	UpdatedAt    time.Time
}

func (i Item) Active() bool { return i.Status == StatusOpen }

func (i Item) Snoozed(now time.Time) bool { return i.SnoozedUntil.After(now) }

func (i Item) SameContent(o Item) bool {
	return i.Title == o.Title &&
		i.Course == o.Course &&
		i.URL == o.URL &&
		i.Description == o.Description
}
