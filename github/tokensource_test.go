package github

import (
	"reflect"
	"testing"
)

func TestMissingScopes(t *testing.T) {
	tests := []struct {
		header string
		want   []string
	}{
		{"repo, workflow, read:org, user", nil},
		// gh auth login defaults
		{"gist, read:org, repo", []string{"workflow", "user"}},
		{"repo, workflow, admin:org, user", nil},
		{"", []string{"repo", "workflow", "read:org", "user"}},
	}
	for _, tt := range tests {
		if got := missingScopes(tt.header); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("missingScopes(%q) = %v, want %v", tt.header, got, tt.want)
		}
	}
}

func TestTokenFromEnvPrecedence(t *testing.T) {
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	if got := tokenFromEnv(); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
	t.Setenv("GITHUB_TOKEN", "b")
	if got := tokenFromEnv(); got != "b" {
		t.Fatalf("expected GITHUB_TOKEN, got %q", got)
	}
	t.Setenv("GH_TOKEN", "a")
	if got := tokenFromEnv(); got != "a" {
		t.Fatalf("expected GH_TOKEN to win, got %q", got)
	}
}

func TestEnvWithout(t *testing.T) {
	got := envWithout([]string{"GH_TOKEN=a", "PATH=/bin", "GITHUB_TOKEN=b", "GH_TOKENX=c"}, tokenEnvVars)
	want := []string{"PATH=/bin", "GH_TOKENX=c"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("envWithout = %v, want %v", got, want)
	}
}
