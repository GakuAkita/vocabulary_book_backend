package handler

import "testing"

func TestValidEmail(t *testing.T) {
	tests := []struct {
		email string
		want  bool
	}{
		{"a@example.com", true},
		{"first.last+tag@example.co.jp", true},
		{"", false},
		{"not-an-email", false},
		{"a@", false},
		{"@example.com", false},
		{"Name <a@example.com>", false},
		{"a@example.com extra", false},
	}

	for _, tt := range tests {
		t.Run(tt.email, func(t *testing.T) {
			if got := validEmail(tt.email); got != tt.want {
				t.Errorf("validEmail(%q) = %v, want %v", tt.email, got, tt.want)
			}
		})
	}
}
