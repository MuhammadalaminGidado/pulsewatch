package monitors

import (
	"regexp"
	"strings"
	"testing"
)

func TestGenerateSlug(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"My API", "my-api-"},
		{"  Prod   Health Check!! ", "prod-health-check-"},
		{"", "monitor-"},
		{"!!!", "monitor-"},
		{strings.Repeat("a", 80), strings.Repeat("a", 40) + "-"},
	}

	suffix := regexp.MustCompile(`^[0-9a-f]{8}$`)
	for _, tc := range cases {
		slug, err := GenerateSlug(tc.name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(slug, tc.want) {
			t.Errorf("GenerateSlug(%q) = %q, want prefix %q", tc.name, slug, tc.want)
		}
		rest := strings.TrimPrefix(slug, tc.want)
		if !suffix.MatchString(rest) {
			t.Errorf("GenerateSlug(%q) suffix %q is not 8 hex chars", tc.name, rest)
		}
	}
}

func TestGenerateSlugUnique(t *testing.T) {
	a, err := GenerateSlug("api")
	if err != nil {
		t.Fatal(err)
	}
	b, err := GenerateSlug("api")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatalf("expected distinct slugs, both were %q", a)
	}
}
