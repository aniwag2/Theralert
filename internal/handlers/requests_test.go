package handlers

import (
	"testing"

	"github.com/aniwag2/theralert/internal/models"
)

func TestGroupPending(t *testing.T) {
	id := func(n int64) *int64 { return &n }
	// Oldest first, as the store returns them.
	got := groupPending([]models.Request{
		{ID: 1, UserID: 10, GroupID: id(1), PatientID: id(100), PatientName: "Pam"},
		{ID: 2, UserID: 10}, // not about a group
		{ID: 3, UserID: 12, GroupID: id(3), GroupName: "No patient"},
		{ID: 4, UserID: 11, GroupID: id(2), PatientID: id(100), PatientName: "Pam"}, // same patient, other group
		{ID: 5, UserID: 11}, // not about a group either: must not join 2
		{ID: 6, UserID: 12, GroupID: id(3), GroupName: "No patient"}, // same sender as 3
	})
	want := []struct {
		about    string
		conflict bool
		ids      []int64
	}{
		{"Pam", true, []int64{1, 4}},
		{"", false, []int64{2}},
		{"No patient", false, []int64{3, 6}},
		{"", false, []int64{5}},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d groups, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.About != w.about || g.Conflict != w.conflict || len(g.Requests) != len(w.ids) {
			t.Errorf("group %d = %+v, want %+v", i, g, w)
			continue
		}
		for j, id := range w.ids {
			if g.Requests[j].ID != id {
				t.Errorf("group %d request %d = %d, want %d", i, j, g.Requests[j].ID, id)
			}
		}
	}
}
