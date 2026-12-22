package main

import (
	"testing"

	"educloud/pkg/model"
)

func TestAuditAllowed(t *testing.T) {
	statuses := []string{model.StatusPending, model.StatusApproved, model.StatusRejected, model.StatusOffline}
	actions := []string{"approve", "reject", "offline"}
	want := map[string]map[string]bool{
		"approve": {
			model.StatusPending: true, model.StatusApproved: false,
			model.StatusRejected: true, model.StatusOffline: true,
		},
		"reject": {
			model.StatusPending: true, model.StatusApproved: false,
			model.StatusRejected: false, model.StatusOffline: false,
		},
		"offline": {
			model.StatusPending: false, model.StatusApproved: true,
			model.StatusRejected: false, model.StatusOffline: false,
		},
	}
	for _, action := range actions {
		for _, st := range statuses {
			if got := auditAllowed(st, action); got != want[action][st] {
				t.Errorf("auditAllowed(%q, %q) = %v, want %v", st, action, got, want[action][st])
			}
		}
	}
	if auditAllowed(model.StatusPending, "unknown") {
		t.Error("unknown action should not be allowed")
	}
	if auditAllowed("", "approve") {
		t.Error("empty status should not be allowed")
	}
}

func TestPreviewExtAndContentTypes(t *testing.T) {
	cases := []struct {
		format, fileName, want string
	}{
		{"pdf", "a.pdf", ".pdf"},
		{".PDF", "a.txt", ".pdf"},
		{"", "demo.MP4", ".mp4"},
		{"", "noext", ""},
		{"mp3", "", ".mp3"},
		{"", `C:\dir.v1\file`, ""}, // 目录中的点不算扩展名
	}
	for _, tc := range cases {
		if got := previewExt(tc.format, tc.fileName); got != tc.want {
			t.Errorf("previewExt(%q, %q) = %q, want %q", tc.format, tc.fileName, got, tc.want)
		}
	}
	// 可预览格式均有 MIME 映射，且为白名单内格式
	for _, ext := range []string{".pdf", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".mp4", ".webm", ".mp3", ".wav", ".m4a", ".ogg"} {
		if ct := previewContentTypes[ext]; ct == "" {
			t.Errorf("missing content type for %s", ext)
		}
	}
	for _, ext := range []string{".exe", ".zip", ".docx", ".pptx", ".txt", ""} {
		if _, ok := previewContentTypes[ext]; ok {
			t.Errorf("%s should not be previewable", ext)
		}
	}
}

func TestValidObjectKey(t *testing.T) {
	valid := "resources/202612/123e4567-e89b-12d3-a456-426614174000.pdf"
	if !validObjectKey(valid) {
		t.Errorf("valid key rejected: %s", valid)
	}
	invalid := []string{
		"",
		"../resources/202612/123e4567-e89b-12d3-a456-426614174000.pdf",
		"resources/202612/../123e4567-e89b-12d3-a456-426614174000.pdf",
		"/resources/202612/123e4567-e89b-12d3-a456-426614174000.pdf",
		"resources/2026/123e4567-e89b-12d3-a456-426614174000.pdf",
		"resources/20261x/123e4567-e89b-12d3-a456-426614174000.pdf",
		"resources/202612/not-a-uuid.pdf",
		"resources/202612/123e4567-e89b-12d3-a456-4266141740", // 非完整 UUID
		"other/202612/123e4567-e89b-12d3-a456-426614174000.pdf",
		"resources/202612/123e4567-e89b-12d3-a456-426614174000\\x.pdf",
	}
	for _, k := range invalid {
		if validObjectKey(k) {
			t.Errorf("invalid key accepted: %q", k)
		}
	}
}

func TestSanitizeExt(t *testing.T) {
	cases := []struct {
		in     string
		want   string
		wantOK bool
	}{
		{"", "", true},
		{".pdf", ".pdf", true},
		{".PDF", ".pdf", true},
		{".mp4", ".mp4", true},
		{"pdf", "", false},
		{".", "", false},
		{".p d f", "", false},
		{".exe.exe.exe.exe", "", false},
		{"../x", "", false},
		{".tar.gz", "", false},
	}
	for _, tc := range cases {
		got, ok := sanitizeExt(tc.in)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("sanitizeExt(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestEscapeLike(t *testing.T) {
	cases := map[string]string{
		"abc":      "abc",
		"100%":     `100\%`,
		"a_b":      `a\_b`,
		`a\b`:      `a\\b`,
		"1 OR 1=1": "1 OR 1=1",
		"%_%":      `\%\_\%`,
	}
	for in, want := range cases {
		if got := escapeLike(in); got != want {
			t.Errorf("escapeLike(%q) = %q, want %q", in, got, want)
		}
	}
}
