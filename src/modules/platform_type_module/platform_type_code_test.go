package platform_type_module

import "testing"

func TestPlatformCodeFromName(t *testing.T) {
	cases := map[string]string{
		"Line OA":                        "line-oa",
		"  Shopee  ":                     "shopee",
		"TikTok Shop!!":                  "tiktok-shop",
		"ร้านเฟซบุ๊ก":                    "platform",
		"Line ไลน์ Shop":                 "line-shop",
		"":                               "platform",
		"a-b_c":                          "a-b-c",
		"abcdefghij klmnopqrst uvwxyz12": "abcdefghij-klmnopqrst-uv",
	}
	for in, want := range cases {
		if got := platformCodeFromName(in); got != want {
			t.Errorf("platformCodeFromName(%q) = %q, want %q", in, got, want)
		}
		if len(platformCodeFromName(in)) > 24 {
			t.Errorf("code for %q longer than 24", in)
		}
	}
}
