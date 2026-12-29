package handlers

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/aniwag2/theralert/internal/auth"
	"github.com/aniwag2/theralert/internal/models"
)

// emailSplit splits a textarea of emails on commas, newlines, or whitespace.
var emailSep = func(r rune) bool {
	return r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t' || r == ';'
}

// Groups renders the staff group-management page (list + create form).
func (h *Handlers) Groups(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	data := h.view(r)

	groups, _ := h.Store.GroupsForOrg(r.Context(), u.OrgID)
	// Attach members to each group for display.
	type groupView struct {
		models.Group
		Members []models.User
	}
	views := make([]groupView, 0, len(groups))
	for _, g := range groups {
		members, _ := h.Store.GroupMembers(r.Context(), g.ID)
		views = append(views, groupView{Group: g, Members: members})
	}
	data["Groups"] = views
	data["Patients"], _ = h.Store.UsersByOrg(r.Context(), u.OrgID, "patient")
	if msg := r.URL.Query().Get("flash"); msg != "" {
		data["Flash"] = msg
	}
	if msg := r.URL.Query().Get("error"); msg != "" {
		data["Error"] = msg
	}
	h.View.Render(w, http.StatusOK, "groups", data)
}

// CreateGroup creates a group with a patient and any number of family members (by email).
func (h *Handlers) CreateGroup(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	name := strings.TrimSpace(r.FormValue("name"))
	patientID, _ := strconv.ParseInt(r.FormValue("patient_id"), 10, 64)
	familyRaw := r.FormValue("family_emails")

	if name == "" {
		http.Redirect(w, r, "/groups?error="+urlEncode("Group name is required."), http.StatusSeeOther)
		return
	}

	patientPtr, ok := h.orgPatient(r.Context(), u.OrgID, patientID)
	if !ok {
		http.Redirect(w, r, "/groups?error="+urlEncode("Selected patient is not valid."), http.StatusSeeOther)
		return
	}

	staffID := u.ID
	g, err := h.Store.CreateGroup(r.Context(), u.OrgID, name, patientPtr, &staffID)
	if err != nil {
		http.Redirect(w, r, "/groups?error="+urlEncode("Could not create group."), http.StatusSeeOther)
		return
	}

	skipped := h.addFamily(r.Context(), g, familyRaw)
	msg := "Group \"" + g.Name + "\" created." + skippedNote(skipped)
	http.Redirect(w, r, "/groups?flash="+urlEncode(msg), http.StatusSeeOther)
}

// orgPatient checks that id is a patient in the org. An id of 0 means "no
// patient" and is valid.
func (h *Handlers) orgPatient(ctx context.Context, orgID, id int64) (*int64, bool) {
	if id == 0 {
		return nil, true
	}
	p, err := h.Store.UserByID(ctx, id)
	if err != nil || p.OrgID != orgID || p.Role != "patient" {
		return nil, false
	}
	return &id, true
}

// addFamily adds registered users to a group by email. It returns
// the emails that aren't registered in the group's org.
func (h *Handlers) addFamily(ctx context.Context, g *models.Group, raw string) (skipped []string) {
	for _, email := range strings.FieldsFunc(raw, emailSep) {
		email = strings.ToLower(email)
		fam, err := h.Store.UserByEmail(ctx, email)
		if err != nil || fam.OrgID != g.OrgID {
			skipped = append(skipped, email)
			continue
		}
		_ = h.Store.AddGroupMember(ctx, g.ID, fam.ID)
	}
	return skipped
}

func skippedNote(skipped []string) string {
	if len(skipped) == 0 {
		return ""
	}
	return " These emails were not registered in your facility and were skipped: " + strings.Join(skipped, ", ")
}

// UpdateGroup saves a group's name and patient, and adds any new family members.
func (h *Handlers) UpdateGroup(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	id, _ := strconv.ParseInt(r.FormValue("group_id"), 10, 64)
	fail := func(msg string) {
		http.Redirect(w, r, "/groups?error="+urlEncode(msg), http.StatusSeeOther)
	}

	g, err := h.Store.GroupByID(r.Context(), u.OrgID, id)
	if err != nil {
		fail("Group not found.")
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		fail("Group name is required.")
		return
	}
	patientID, _ := strconv.ParseInt(r.FormValue("patient_id"), 10, 64)
	patient, ok := h.orgPatient(r.Context(), u.OrgID, patientID)
	if !ok {
		fail("Selected patient is not valid.")
		return
	}
	if err := h.Store.UpdateGroup(r.Context(), u.OrgID, g.ID, name, patient); err != nil {
		fail("Could not update group.")
		return
	}
	skipped := h.addFamily(r.Context(), g, r.FormValue("family_emails"))
	http.Redirect(w, r, "/groups?flash="+urlEncode("Group \""+name+"\" updated."+skippedNote(skipped)), http.StatusSeeOther)
}

// RemoveMember takes a family member out of a group. Their account is kept.
func (h *Handlers) RemoveMember(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	groupID, _ := strconv.ParseInt(r.FormValue("group_id"), 10, 64)
	userID, _ := strconv.ParseInt(r.FormValue("user_id"), 10, 64)
	if err := h.Store.RemoveGroupMember(r.Context(), u.OrgID, groupID, userID); err != nil {
		http.Redirect(w, r, "/groups?error="+urlEncode("Could not remove that family member."), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/groups?flash="+urlEncode("Family member removed from the group."), http.StatusSeeOther)
}

// DeleteGroup removes a group and its events/memberships.
func (h *Handlers) DeleteGroup(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	id, _ := strconv.ParseInt(r.FormValue("group_id"), 10, 64)
	if err := h.Store.DeleteGroup(r.Context(), u.OrgID, id); err != nil {
		http.Redirect(w, r, "/groups?error="+urlEncode("Could not delete group."), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/groups?flash="+urlEncode("Group deleted."), http.StatusSeeOther)
}
