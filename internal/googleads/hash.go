package googleads

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// NormalizeAndHashEmail normalizes an email address following Google's rules
// and returns its SHA-256 hex digest.
//
// Google requires:
//   - Lowercase + trim whitespace
//   - For gmail.com / googlemail.com: strip dots and plus-suffixes from the username
func NormalizeAndHashEmail(email string) string {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" {
		return ""
	}

	parts := strings.SplitN(email, "@", 2)
	if len(parts) != 2 {
		return hashSHA256(email)
	}

	username, domain := parts[0], parts[1]

	if domain == "gmail.com" || domain == "googlemail.com" {
		if idx := strings.Index(username, "+"); idx != -1 {
			username = username[:idx]
		}
		username = strings.ReplaceAll(username, ".", "")
	}

	return hashSHA256(username + "@" + domain)
}

// NormalizeAndHashPhone normalizes a phone number and returns its SHA-256 hex digest.
// Expects E.164 format (e.g., "+14155551234"). Strips spaces, dashes, parentheses.
func NormalizeAndHashPhone(phone string) string {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return ""
	}

	replacer := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "")
	phone = replacer.Replace(phone)

	return hashSHA256(strings.ToLower(phone))
}

func hashSHA256(s string) string {
	h := sha256.Sum256([]byte(s))
	return fmt.Sprintf("%x", h)
}
