package config

import "testing"

func TestParseCatalogURL(t *testing.T) {
	valid := map[string]string{
		"":                                 "",
		"  ":                               "",
		"https://github.com/iwwwanow/owo":  "https://github.com/iwwwanow/owo",
		"https://github.com/iwwwanow/owo/": "https://github.com/iwwwanow/owo",
		"https://github.com/iwwwanow/community-js": "https://github.com/iwwwanow/community-js",
		"https://github.com/some_org/repo.name-1":  "https://github.com/some_org/repo.name-1",
	}
	for raw, want := range valid {
		got, err := ParseCatalogURL(raw)
		if err != nil || got != want {
			t.Errorf("ParseCatalogURL(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	invalid := []string{
		"http://github.com/iwwwanow/owo",
		"https://gitlab.com/iwwwanow/owo",
		"https://user@github.com/iwwwanow/owo",
		"https://github.com/iwwwanow/owo?x=1",
		"https://github.com/iwwwanow/owo#frag",
		"https://github.com/iwwwanow",
		"https://github.com/iwwwanow/owo/extra",
		"https://github.com/../owo",
		"https://github.com/iwwwanow/..",
		"https://github.com/iwwwanow/ow%20o",
		"https://github.com/iwwwanow/owo\\x",
		"https://github.com/iwwwanow/bad$name",
		"https://github.com//owo",
		"not a url",
	}
	for _, raw := range invalid {
		if _, err := ParseCatalogURL(raw); err == nil {
			t.Errorf("ParseCatalogURL(%q) expected error", raw)
		}
	}
}
