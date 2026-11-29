package handler

import "net/mail"

// validEmail reports whether email is a bare address like "a@example.com".
// It rejects the "Name <a@example.com>" form that mail.ParseAddress also accepts.
func validEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email
}

// validUUID reports whether s looks like "3f2a1b4c-0d5e-4f60-8a7b-9c0d1e2f3a4b":
// 36 characters, hex digits, with dashes at positions 8, 13, 18 and 23.
func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			isHex := ('0' <= c && c <= '9') || ('a' <= c && c <= 'f') || ('A' <= c && c <= 'F')
			if !isHex {
				return false
			}
		}
	}
	return true
}
