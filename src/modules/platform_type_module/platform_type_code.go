package platform_type_module

import "strings"

// maxGeneratedCodeLen leaves room under the 30-char column for a "-NN" suffix.
const maxGeneratedCodeLen = 24

// platformCodeFromName derives a platform's machine code from its display
// name: lower-case a-z/0-9 runs joined by "-". A name with no usable ASCII
// characters (e.g. Thai only) becomes "platform"; the caller adds a numeric
// suffix when the code is already taken.
func platformCodeFromName(name string) string {
	var b strings.Builder
	pendingDash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if pendingDash && b.Len() > 0 {
				b.WriteByte('-')
			}
			pendingDash = false
			b.WriteRune(r)
		} else {
			pendingDash = true
		}
	}

	code := b.String()
	if len(code) > maxGeneratedCodeLen {
		code = strings.TrimRight(code[:maxGeneratedCodeLen], "-")
	}
	if code == "" {
		return "platform"
	}
	return code
}
