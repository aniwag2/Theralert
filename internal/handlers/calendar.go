package handlers

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aniwag2/theralert/internal/auth"
	"github.com/aniwag2/theralert/internal/models"
)

// Occurrence is a single rendered instance of an event on a given day.
type Occurrence struct {
	Event models.Event
	Start time.Time
}

// dayCell is one cell in the month grid.
type dayCell struct {
	Date        time.Time
	InMonth     bool
	IsToday     bool
	Occurrences []Occurrence
}

// Calendar renders a month grid of events for a group.
func (h *Handlers) Calendar(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	data := h.view(r)
	if msg := r.URL.Query().Get("flash"); msg != "" {
		data["Flash"] = msg
	}
	if msg := r.URL.Query().Get("error"); msg != "" {
		data["Error"] = msg
	}

	// Resolve which groups this user may view.
	var groups []models.Group
	if u.IsStaffSide() {
		groups, _ = h.Store.GroupsForOrg(r.Context(), u.OrgID)
	} else {
		groups, _ = h.Store.GroupsForUser(r.Context(), u.ID)
	}
	data["NoGroups"] = len(groups) == 0
	// Everyone in the facility can also open the common calendar.
	groups = append(groups, *models.FacilityCalendar(u.OrgID))
	data["Groups"] = groups

	// Selected calendar (default first). Only calendars in the list are allowed.
	selected := &groups[0]
	for i := range groups {
		if groups[i].Key() == r.URL.Query().Get("group") {
			selected = &groups[i]
		}
	}
	data["Selected"] = selected

	loc := h.location()

	// Month navigation (?y=&m=), default current month.
	now := time.Now().In(loc)
	year, _ := strconv.Atoi(r.URL.Query().Get("y"))
	month, _ := strconv.Atoi(r.URL.Query().Get("m"))
	if year == 0 || month < 1 || month > 12 {
		year, month = now.Year(), int(now.Month())
	}
	monthStart := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, loc)
	monthEnd := monthStart.AddDate(0, 1, 0)

	// Grid spans whole weeks (Sun..Sat) covering the month.
	gridStart := monthStart.AddDate(0, 0, -int(monthStart.Weekday()))
	gridEnd := monthEnd
	if wd := monthEnd.Weekday(); wd != time.Sunday {
		gridEnd = monthEnd.AddDate(0, 0, int(7-wd))
	}

	events, _ := h.Store.EventsForCalendar(r.Context(), u.OrgID, selected.ID, gridStart, gridEnd)
	occByDay := expandOccurrences(events, gridStart, gridEnd, loc)

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	var weeks [][]dayCell
	for d := gridStart; d.Before(gridEnd); d = d.AddDate(0, 0, 7) {
		week := make([]dayCell, 7)
		for i := 0; i < 7; i++ {
			day := d.AddDate(0, 0, i)
			key := day.Format("2006-01-02")
			week[i] = dayCell{
				Date:        day,
				InMonth:     day.Month() == time.Month(month),
				IsToday:     day.Equal(today),
				Occurrences: occByDay[key],
			}
		}
		weeks = append(weeks, week)
	}

	data["Weeks"] = weeks
	data["MonthLabel"] = monthStart.Format("January 2006")
	prev := monthStart.AddDate(0, 0, -1)
	next := monthEnd
	data["Year"], data["Month"] = year, month
	data["PrevY"], data["PrevM"] = prev.Year(), int(prev.Month())
	data["NextY"], data["NextM"] = next.Year(), int(next.Month())
	data["Today"] = now
	data["CanEdit"] = u.IsStaffSide()
	data["Recent"], _ = h.Store.RecentEvents(r.Context(), u.OrgID, selected.ID, 8)

	h.View.Render(w, http.StatusOK, "calendar", data)
}

// expandOccurrences turns events (incl. weekly recurring) into per-day occurrences
// within [from,to), keyed by YYYY-MM-DD.
func expandOccurrences(events []models.Event, from, to time.Time, loc *time.Location) map[string][]Occurrence {
	out := make(map[string][]Occurrence)
	add := func(e models.Event, start time.Time) {
		if start.Before(from) || !start.Before(to) {
			return
		}
		key := start.In(loc).Format("2006-01-02")
		out[key] = append(out[key], Occurrence{Event: e, Start: start.In(loc)})
	}
	for _, e := range events {
		start := e.StartsAt.In(loc)
		switch e.Recurrence {
		case "weekly":
			// Advance to the first occurrence within the window, then step weekly.
			occ := start
			for occ.Before(from) {
				occ = occ.AddDate(0, 0, 7)
			}
			for occ.Before(to) {
				add(e, occ)
				occ = occ.AddDate(0, 0, 7)
			}
		default:
			add(e, start)
		}
	}
	return out
}

// eventForm holds the validated fields of the add and edit event forms.
type eventForm struct {
	Category, Title, Description, Recurrence string
	Start                                    time.Time
}

// parseEventForm validates an event form. now is used for "log now". The second
// result is a user-facing error message, or "" when the form is valid.
func parseEventForm(r *http.Request, now time.Time, loc *time.Location) (eventForm, string) {
	f := eventForm{
		Category:    r.FormValue("category"),
		Title:       strings.TrimSpace(r.FormValue("title")),
		Description: strings.TrimSpace(r.FormValue("description")),
		Recurrence:  r.FormValue("recurrence"),
		Start:       now,
	}
	if f.Category != "therapy" && f.Category != "activity" && f.Category != "appointment" {
		f.Category = "activity"
	}
	if f.Recurrence != "weekly" {
		f.Recurrence = "none"
	}
	if f.Title == "" {
		return f, "Title is required."
	}
	if r.FormValue("when") != "now" && r.FormValue("datetime") != "" {
		// HTML datetime-local is interpreted in the app timezone.
		t, err := time.ParseInLocation(datetimeLocal, r.FormValue("datetime"), loc)
		if err != nil {
			return f, "Invalid date/time."
		}
		f.Start = t
	}
	return f, ""
}

// datetimeLocal is the value format of an HTML datetime-local input.
const datetimeLocal = "2006-01-02T15:04"

// calendarURL links to a calendar, on the month containing t if given.
func calendarURL(g *models.Group, t time.Time) string {
	url := "/calendar?group=" + g.Key()
	if !t.IsZero() {
		url += "&y=" + strconv.Itoa(t.Year()) + "&m=" + strconv.Itoa(int(t.Month()))
	}
	return url
}

func (h *Handlers) location() *time.Location {
	if h.Loc == nil {
		return time.Local
	}
	return h.Loc
}

// calendarByKey resolves a form's group_id, which is a group id or "facility".
func (h *Handlers) calendarByKey(ctx context.Context, orgID int64, key string) (*models.Group, error) {
	if key == "facility" {
		return models.FacilityCalendar(orgID), nil
	}
	id, _ := strconv.ParseInt(key, 10, 64)
	return h.Store.GroupByID(ctx, orgID, id)
}

// CreateEvent logs an event (real-time activity, future one-time, or weekly recurring).
func (h *Handlers) CreateEvent(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	g, err := h.calendarByKey(r.Context(), u.OrgID, r.FormValue("group_id"))
	if err != nil {
		http.Error(w, "Group not found", http.StatusNotFound)
		return
	}
	redirect := calendarURL(g, time.Time{})

	f, msg := parseEventForm(r, time.Now(), h.location())
	if msg != "" {
		http.Redirect(w, r, redirect+"&error="+urlEncode(msg), http.StatusSeeOther)
		return
	}
	e := &models.Event{
		OrgID:       u.OrgID,
		GroupID:     g.ID,
		Category:    f.Category,
		Title:       f.Title,
		Description: f.Description,
		StartsAt:    f.Start,
		Recurrence:  f.Recurrence,
		CreatedBy:   &u.ID,
	}
	if _, err := h.Store.CreateEvent(r.Context(), e); err != nil {
		http.Redirect(w, r, redirect+"&error="+urlEncode("Could not save event."), http.StatusSeeOther)
		return
	}

	// Notify patient + family (in-app + email), honoring mute preferences.
	// Facility events don't notify anyone.
	h.notifyGroup(r.Context(), e, g, eventAdded)
	h.refreshCalendars(r.Context(), e, g)

	http.Redirect(w, r, redirect+"&flash="+urlEncode("Event added."), http.StatusSeeOther)
}

// eventAndGroup loads an event in the user's org, with its calendar.
func (h *Handlers) eventAndGroup(r *http.Request) (*models.Event, *models.Group, error) {
	u := auth.UserFrom(r.Context())
	id, _ := strconv.ParseInt(r.FormValue("event_id"), 10, 64)
	e, err := h.Store.EventByID(r.Context(), u.OrgID, id)
	if err != nil {
		return nil, nil, err
	}
	if e.GroupID == 0 {
		return e, models.FacilityCalendar(u.OrgID), nil
	}
	g, err := h.Store.GroupByID(r.Context(), u.OrgID, e.GroupID)
	return e, g, err
}

// EditEventForm renders the edit page for one event.
func (h *Handlers) EditEventForm(w http.ResponseWriter, r *http.Request) {
	e, g, err := h.eventAndGroup(r)
	if err != nil {
		http.Redirect(w, r, "/calendar?error="+urlEncode("That event no longer exists."), http.StatusSeeOther)
		return
	}
	data := h.view(r)
	if msg := r.URL.Query().Get("error"); msg != "" {
		data["Error"] = msg
	}
	start := e.StartsAt.In(h.location())
	data["Event"] = e
	data["Group"] = g
	data["DateTime"] = start.Format(datetimeLocal)
	data["BackURL"] = calendarURL(g, start)
	h.View.Render(w, http.StatusOK, "event_edit", data)
}

// UpdateEvent saves changes to an event and notifies the group. Editing a weekly
// event changes the whole series.
func (h *Handlers) UpdateEvent(w http.ResponseWriter, r *http.Request) {
	e, g, err := h.eventAndGroup(r)
	if err != nil {
		http.Redirect(w, r, "/calendar?error="+urlEncode("That event no longer exists."), http.StatusSeeOther)
		return
	}
	editURL := "/events/edit?event_id=" + strconv.FormatInt(e.ID, 10)
	if r.FormValue("datetime") == "" {
		http.Redirect(w, r, editURL+"&error="+urlEncode("Date and time are required."), http.StatusSeeOther)
		return
	}
	loc := h.location()
	f, msg := parseEventForm(r, time.Now(), loc)
	if msg != "" {
		http.Redirect(w, r, editURL+"&error="+urlEncode(msg), http.StatusSeeOther)
		return
	}
	// The form has minute precision, so keep the exact start if it wasn't changed.
	if f.Start.Format(datetimeLocal) == e.StartsAt.In(loc).Format(datetimeLocal) {
		f.Start = e.StartsAt
	}
	back := calendarURL(g, f.Start.In(loc))
	if f == (eventForm{e.Category, e.Title, e.Description, e.Recurrence, e.StartsAt}) {
		http.Redirect(w, r, back+"&flash="+urlEncode("No changes to save."), http.StatusSeeOther)
		return
	}
	e.Category, e.Title, e.Description, e.Recurrence, e.StartsAt = f.Category, f.Title, f.Description, f.Recurrence, f.Start
	if err := h.Store.UpdateEvent(r.Context(), e); err != nil {
		http.Redirect(w, r, editURL+"&error="+urlEncode("Could not save event."), http.StatusSeeOther)
		return
	}
	h.notifyGroup(r.Context(), e, g, eventUpdated)
	h.refreshCalendars(r.Context(), e, g)
	http.Redirect(w, r, back+"&flash="+urlEncode("Event updated."), http.StatusSeeOther)
}

// DeleteEvent removes an event (staff/admin only) and notifies the group.
func (h *Handlers) DeleteEvent(w http.ResponseWriter, r *http.Request) {
	e, g, err := h.eventAndGroup(r)
	if err != nil {
		http.Redirect(w, r, "/calendar?error="+urlEncode("That event no longer exists."), http.StatusSeeOther)
		return
	}
	back := calendarURL(g, time.Time{})
	if err := h.Store.DeleteEvent(r.Context(), e.OrgID, e.ID); err != nil {
		http.Redirect(w, r, back+"&error="+urlEncode("Could not delete event."), http.StatusSeeOther)
		return
	}
	h.notifyGroup(r.Context(), e, g, eventCancelled)
	h.refreshCalendars(r.Context(), e, g)
	http.Redirect(w, r, back+"&flash="+urlEncode("Event deleted."), http.StatusSeeOther)
}
