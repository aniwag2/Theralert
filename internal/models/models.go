package models

import (
	"strconv"
	"time"
)

type Organization struct {
	ID            int64
	Name          string
	Slug          string
	BillingStatus string
	AllowedCIDRs  string
	CreatedAt     time.Time
}

type User struct {
	ID           int64
	OrgID        int64
	Name         string
	Email        string
	PasswordHash string
	Role         string // admin | staff | patient | family
	CreatedAt    time.Time
}

func (u User) IsStaffSide() bool { return u.Role == "admin" || u.Role == "staff" }

type Group struct {
	ID          int64
	OrgID       int64
	Name        string
	PatientID   *int64
	StaffID     *int64
	PatientName string // joined, optional
	CreatedAt   time.Time
}

// FacilityCalendar stands in for a group on the facility-wide common calendar.
func FacilityCalendar(orgID int64) *Group {
	return &Group{OrgID: orgID, Name: "Facility calendar"}
}

// IsFacility reports whether this is the facility calendar rather than a group.
func (g Group) IsFacility() bool { return g.ID == 0 }

// Key identifies the calendar in URLs and forms.
func (g Group) Key() string {
	if g.IsFacility() {
		return "facility"
	}
	return strconv.FormatInt(g.ID, 10)
}

// HasPatient reports whether the given user is the group's patient.
func (g Group) HasPatient(userID int64) bool { return g.PatientID != nil && *g.PatientID == userID }

type Event struct {
	ID          int64
	OrgID       int64
	GroupID     int64  // 0 = the facility (common) calendar
	Category    string // therapy | activity | appointment
	Title       string
	Description string
	StartsAt    time.Time
	EndsAt      *time.Time
	Recurrence  string // none | weekly
	CreatedBy   *int64
	CreatedAt   time.Time
}

// Request is a family member's request for the facility's admins to decide.
type Request struct {
	ID            int64
	OrgID         int64
	GroupID       *int64
	UserID        int64
	Title         string
	Details       string
	Status        string // pending | approved | declined
	AdminNote     string
	DecidedAt     *time.Time
	CreatedAt     time.Time
	UserName      string // joined
	GroupName     string // joined, "" if none
	PatientID     *int64 // joined, the group's patient
	PatientName   string // joined, "" if none
	DecidedByName string // joined, "" if undecided
}

type Notification struct {
	ID        int64
	OrgID     int64
	UserID    int64
	EventID   *int64
	Message   string
	Details   string // optional free text shown under the message
	ReadAt    *time.Time
	CreatedAt time.Time
}
