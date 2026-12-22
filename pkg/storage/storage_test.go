package storage

import (
	"strings"
	"testing"
	"time"
)

func TestSanitizeHeaderFilename(t *testing.T) {
	cases := map[string]string{
		"report.pdf":      "report.pdf",
		`a"b\c;d.pdf`:     "abcd.pdf",
		"line\nbreak.pdf": "linebreak.pdf",
		"中文名称.pdf":        ".pdf",
		"":                "",
	}
	for in, want := range cases {
		if got := sanitizeHeaderFilename(in); got != want {
			t.Errorf("sanitizeHeaderFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPresignGetInline(t *testing.T) {
	s, err := New("127.0.0.1:9000", "127.0.0.1:9000", "ak", "sk", "educloud", false)
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.PresignGetInline(t.Context(), "resources/202612/abc.pdf", "application/pdf", "课件 1.pdf", 10*time.Minute)
	if err != nil {
		t.Fatalf("presign inline: %v", err)
	}
	for _, sub := range []string{"response-content-type=application%2Fpdf", "response-content-disposition=inline", "X-Amz-Expires=600"} {
		if !strings.Contains(u, sub) {
			t.Errorf("url %q missing %q", u, sub)
		}
	}
	u2, err := s.PresignGetInline(t.Context(), "resources/202612/abc.pdf", "", "", 5*time.Minute)
	if err != nil {
		t.Fatalf("presign inline empty meta: %v", err)
	}
	if !strings.Contains(u2, "response-content-disposition=inline") || strings.Contains(u2, "response-content-type") {
		t.Errorf("unexpected url for empty meta: %q", u2)
	}
}
