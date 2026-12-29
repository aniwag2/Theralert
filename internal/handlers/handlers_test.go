package handlers

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	tests := []struct {
		name, remote, cf, xff, want string
	}{
		{"tunnel via Docker bridge", "172.18.0.1:5000", "203.0.113.7", "", "203.0.113.7"},
		{"tunnel via loopback", "127.0.0.1:5000", "203.0.113.7", "", "203.0.113.7"},
		{"IPv6 visitor", "127.0.0.1:5000", "2001:db8::7", "", "2001:db8::7"},
		{"forged X-Forwarded-For through tunnel", "172.18.0.1:5000", "198.51.100.9", "203.0.113.7, 198.51.100.9", "198.51.100.9"},
		{"forged X-Forwarded-For alone", "198.51.100.9:5000", "", "203.0.113.7", "198.51.100.9"},
		{"forged CF header from public peer", "198.51.100.9:5000", "203.0.113.7", "", "198.51.100.9"},
		{"malformed CF header", "127.0.0.1:5000", "nonsense", "", "<nil>"},
		{"no headers", "198.51.100.9:5000", "", "", "198.51.100.9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/register", nil)
			r.RemoteAddr = tt.remote
			if tt.cf != "" {
				r.Header.Set("CF-Connecting-IP", tt.cf)
			}
			if tt.xff != "" {
				r.Header.Set("X-Forwarded-For", tt.xff)
			}
			if got := clientIP(r).String(); got != tt.want {
				t.Errorf("clientIP() = %s, want %s", got, tt.want)
			}
		})
	}
}
