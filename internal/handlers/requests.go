package handlers

import (
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/aniwag2/theralert/internal/auth"
	"github.com/aniwag2/theralert/internal/models"
)

const (
	maxRequestTitle = 120
	maxRequestText  = 2000
)

// Requests shows family members their own requests and a form to send one, and
// shows admins the requests waiting for a decision.
func (h *Handlers) Requests(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	data := h.view(r)
	if u.Role == "admin" {
		pending, _ := h.Store.PendingRequests(r.Context(), u.OrgID)
		data["Pending"] = groupPending(pending)
		data["Decided"], _ = h.Store.DecidedRequests(r.Context(), u.OrgID, 30)
	} else {
		data["Mine"], _ = h.Store.RequestsByUser(r.Context(), u.ID, 50)
		data["Groups"], _ = h.Store.GroupsForUser(r.Context(), u.ID)
	}
	if msg := r.URL.Query().Get("flash"); msg != "" {
		data["Flash"] = msg
	}
	if msg := r.URL.Query().Get("error"); msg != "" {
		data["Error"] = msg
	}
	h.View.Render(w, http.StatusOK, "requests", data)
}

// pendingGroup is a set of open requests about the same patient.
type pendingGroup struct {
	About    string // patient or group name, "" if the request isn't about a group
	Conflict bool   // different people are asking, so the requests may clash
	Requests []models.Request
}

// groupPending puts open requests about the same patient together so an admin
// sees every side before deciding. Groups are ordered by their oldest request;
// requests that aren't about a group stay on their own. Nothing is decided or
// ranked here: that is up to the admin.
func groupPending(pending []models.Request) []pendingGroup {
	var out []pendingGroup
	index := map[string]int{}
	for _, q := range pending {
		if q.GroupID == nil {
			out = append(out, pendingGroup{Requests: []models.Request{q}})
			continue
		}
		// A patient can have more than one group, so match on the patient first.
		key, about := "group:"+strconv.FormatInt(*q.GroupID, 10), q.GroupName
		if q.PatientID != nil {
			key, about = "patient:"+strconv.FormatInt(*q.PatientID, 10), q.PatientName
		}
		i, ok := index[key]
		if !ok {
			i = len(out)
			index[key] = i
			out = append(out, pendingGroup{About: about})
		}
		g := &out[i]
		if len(g.Requests) > 0 && g.Requests[0].UserID != q.UserID {
			g.Conflict = true
		}
		g.Requests = append(g.Requests, q)
	}
	return out
}

// CreateRequest sends a family member's request to the facility's admins.
func (h *Handlers) CreateRequest(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	title := strings.TrimSpace(r.FormValue("title"))
	details := strings.TrimSpace(r.FormValue("details"))
	fail := func(msg string) {
		http.Redirect(w, r, "/requests?error="+urlEncode(msg), http.StatusSeeOther)
	}
	if title == "" {
		fail("Please say what you need.")
		return
	}
	if utf8.RuneCountInString(title) > maxRequestTitle || utf8.RuneCountInString(details) > maxRequestText {
		fail("That request is too long.")
		return
	}

	// The group is optional, but must be one the sender belongs to.
	var groupID *int64
	if id, _ := strconv.ParseInt(r.FormValue("group_id"), 10, 64); id != 0 {
		if in, err := h.Store.UserInGroup(r.Context(), u.ID, id); err != nil || !in {
			fail("Selected group is not valid.")
			return
		}
		groupID = &id
	}
	if err := h.Store.CreateRequest(r.Context(), u.OrgID, u.ID, groupID, title, details); err != nil {
		fail("Could not send your request.")
		return
	}

	msg := fmt.Sprintf("New request from %s: %s", u.Name, title)
	admins, _ := h.Store.UsersByOrg(r.Context(), u.OrgID, "admin")
	for _, a := range admins {
		h.notifyRequest(r, a, "Theralert: new family request", msg, details)
	}
	http.Redirect(w, r, "/requests?flash="+urlEncode("Your request was sent to the admins."), http.StatusSeeOther)
}

// DecideRequest approves or declines a request and tells the sender.
func (h *Handlers) DecideRequest(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	id, _ := strconv.ParseInt(r.FormValue("request_id"), 10, 64)
	status := r.FormValue("decision")
	note := strings.TrimSpace(r.FormValue("note"))
	fail := func(msg string) {
		http.Redirect(w, r, "/requests?error="+urlEncode(msg), http.StatusSeeOther)
	}
	if status != "approved" && status != "declined" {
		fail("Choose approve or decline.")
		return
	}
	if utf8.RuneCountInString(note) > maxRequestText {
		fail("That note is too long.")
		return
	}
	q, err := h.Store.DecideRequest(r.Context(), u.OrgID, id, u.ID, status, note)
	if err != nil {
		fail("That request was already decided or no longer exists.")
		return
	}
	if sender, err := h.Store.UserByID(r.Context(), q.UserID); err == nil {
		h.notifyRequest(r, *sender, "Theralert: your request was "+status,
			fmt.Sprintf("Your request was %s: %s", status, q.Title), note)
	}
	http.Redirect(w, r, "/requests?flash="+urlEncode("Request "+status+"."), http.StatusSeeOther)
}

// notifyRequest sends one request notification. Only "Mute everything" applies,
// because requests have no event category.
func (h *Handlers) notifyRequest(r *http.Request, to models.User, subject, msg, details string) {
	prefs, _ := h.Store.MutePrefs(r.Context(), to.ID)
	if prefs["all"] {
		return
	}
	body := fmt.Sprintf(`<div style="font-family:Arial,sans-serif;line-height:1.6;color:#333;max-width:560px;">
  <p><strong>%s</strong></p>
  <p style="white-space:pre-line;">%s</p>
  <p>Open the Requests page in Theralert to see more.</p>
  <hr style="border:0;border-top:1px solid #eee;margin:20px 0;">
  <p style="font-size:0.85em;color:#999;">You can mute notifications anytime from your Notifications page.
  This is an automated message; please don't reply.</p>
</div>`, html.EscapeString(msg), html.EscapeString(details))
	h.deliver(r.Context(), to, nil, msg, details, subject, body)
}
