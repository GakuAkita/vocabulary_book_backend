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

func TestValidUUID(t *testing.T) {
	tests := []struct {
		id   string
		want bool
	}{
		{"3f2a1b4c-0d5e-4f60-8a7b-9c0d1e2f3a4b", true},
		{"3F2A1B4C-0D5E-4F60-8A7B-9C0D1E2F3A4B", true}, // upper case is valid too
		{"", false},
		{"abc", false},
		{"3f2a1b4c0d5e4f608a7b9c0d1e2f3a4b", false},      // no dashes
		{"3f2a1b4c-0d5e-4f60-8a7b-9c0d1e2f3a4", false},   // too short
		{"3f2a1b4c-0d5e-4f60-8a7b-9c0d1e2f3a4bc", false}, // too long
		{"3f2a1b4c-0d5e-4f60-8a7b-9c0d1e2f3a4g", false},  // 'g' is not hex
		{"3f2a1b4c_0d5e-4f60-8a7b-9c0d1e2f3a4b", false},  // wrong separator
		{"3f2a1b4-c0d5e-4f60-8a7b-9c0d1e2f3a4b", false},  // dash in the wrong place
	}

	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			if got := validUUID(tt.id); got != tt.want {
				t.Errorf("validUUID(%q) = %v, want %v", tt.id, got, tt.want)
			}
		})
	}
}
