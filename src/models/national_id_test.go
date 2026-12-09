package models

import "testing"

func TestValidNationalID(t *testing.T) {
	valid := []string{"1101700230708", "3100600122127", "1234567890121"}
	for _, id := range valid {
		// 1234567890121 is the well-known example whose check digit is 1.
		if !ValidNationalID(id) {
			t.Errorf("%s should be valid", id)
		}
	}
	invalid := []string{"", "123", "1234567890123", "110170023070", "11017002307085", "abcdefghijklm", "1101700230709"}
	for _, id := range invalid {
		if ValidNationalID(id) {
			t.Errorf("%q should be invalid", id)
		}
	}
}

func TestNormalizeAndMaskNationalID(t *testing.T) {
	if got := NormalizeNationalID(" 1-1017-00230-70-8 "); got != "1101700230708" {
		t.Errorf("normalize = %q", got)
	}
	if got := MaskNationalID("1101700230708"); got != "•••••••••0708" {
		t.Errorf("mask = %q", got)
	}
	if MaskNationalID("123") != "" {
		t.Error("a malformed ID masks to empty")
	}
}
