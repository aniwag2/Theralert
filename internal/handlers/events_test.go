package handlers

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aniwag2/theralert/internal/models"
)

func TestParseEventForm(t *testing.T) {
	loc := time.FixedZone("EST", -5*3600)
	now := time.Date(2026, 12, 28, 9, 30, 15, 0, loc)
	at := time.Date(2027, 1, 4, 15, 0, 0, 0, loc)
	tests := []struct {
		name, form, wantErr string
		want                eventForm
	}{
		{"log now", "title=Walk&category=activity&when=now", "", eventForm{"activity", "Walk", "", "none", now}},
		{"scheduled weekly", "title=+PT+&category=therapy&when=scheduled&datetime=2027-01-04T15:00&recurrence=weekly&description=+gym+", "",
			eventForm{"therapy", "PT", "gym", "weekly", at}},
		{"edit form sends no when", "title=PT&category=therapy&datetime=2027-01-04T15:00", "", eventForm{"therapy", "PT", "", "none", at}},
		{"unknown category and recurrence", "title=X&category=zzz&recurrence=daily", "", eventForm{"activity", "X", "", "none", now}},
		{"blank title", "title=+++", "Title is required.", eventForm{}},
		{"bad date", "title=X&when=scheduled&datetime=nope", "Invalid date/time.", eventForm{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/events", strings.NewReader(tt.form))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			got, msg := parseEventForm(r, now, loc)
			if msg != tt.wantErr {
				t.Fatalf("error = %q, want %q", msg, tt.wantErr)
			}
			if msg == "" && got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestCalendarURL(t *testing.T) {
	month := time.Date(2027, 3, 9, 0, 0, 0, 0, time.UTC)
	if got := calendarURL(&models.Group{ID: 7}, month); got != "/calendar?group=7&y=2027&m=3" {
		t.Errorf("group URL = %s", got)
	}
	if got := calendarURL(models.FacilityCalendar(1), time.Time{}); got != "/calendar?group=facility" {
		t.Errorf("facility URL = %s", got)
	}
}

// Details may contain line breaks, which would split an SSE frame.
func TestLivePayloadIsOneLine(t *testing.T) {
	raw, _ := url.QueryUnescape("Bring shoes%0D%0A%0Aevent: fake")
	got := livePayload("Therapy: PT", raw)
	if strings.ContainsAny(got, "\r\n") {
		t.Fatalf("payload spans lines: %q", got)
	}
	var back map[string]string
	if err := json.Unmarshal([]byte(got), &back); err != nil || back["details"] != raw {
		t.Errorf("details = %q (%v), want %q", back["details"], err, raw)
	}
}
