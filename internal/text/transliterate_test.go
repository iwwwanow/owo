package text

import "testing"

func TestTransliterateToLatin(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Привет мир", "Privet mir"},
		{"O'Brien", "OBrien"},
		{"ёЁ йЙ щЩ ъь", "ioIo iI shchShch "},
		{"test/путь с пробелом", "test/put s probelom"},
		{"user@example.com", "user@example.com"},
		{"100%", "100%"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := TransliterateToLatin(tc.in); got != tc.want {
			t.Errorf("TransliterateToLatin(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestTransliteratePathSegments(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"photo.png", "photo.png"},
		{"dir/файл 1.jpg", "dir/fail%201.jpg"},
		{"/dir/файл.jpg", "/dir/fail.jpg"},
		{"a//b", "a//b"},
	}
	for _, tc := range cases {
		if got := TransliteratePathSegments(tc.in); got != tc.want {
			t.Errorf("TransliteratePathSegments(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
