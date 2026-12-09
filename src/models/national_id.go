package models

import "strings"

// NormalizeNationalID keeps only the digits of a Thai national ID, so
// "1-2345-67890-12-1" and "1234567890121" are the same.
func NormalizeNationalID(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ValidNationalID reports whether s (digits only, see NormalizeNationalID)
// is a valid 13-digit Thai national ID: the last digit is a check digit
// over the first twelve.
func ValidNationalID(s string) bool {
	if len(s) != 13 {
		return false
	}
	sum := 0
	for i := 0; i < 12; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
		sum += int(s[i]-'0') * (13 - i)
	}
	check := (11 - sum%11) % 10
	return int(s[12]-'0') == check
}

// MaskNationalID hides all but the last 4 digits ("x-xxxx-xxxxx-x2-1" style
// is overkill; the tail is enough to tell people apart).
func MaskNationalID(s string) string {
	if len(s) != 13 {
		return ""
	}
	return strings.Repeat("•", 9) + s[9:]
}
