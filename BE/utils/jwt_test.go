package utils

import (
	"strings"
	"testing"
)

func TestGetJWTSecret_RejectsWeakOrPlaceholderSecrets(t *testing.T) {
	cases := []struct {
		name   string
		secret string
		ok     bool
	}{
		{"empty", "", false},
		{"whitespace only", "   ", false},
		{"short", "changeme", false},
		{"one byte under minimum", strings.Repeat("a", MinJWTSecretBytes-1), false},
		{"placeholder from .env.example", "<generate: openssl rand -hex 64>", false},
		{"exactly minimum", strings.Repeat("a", MinJWTSecretBytes), true},
		{"hex of 64 random bytes", strings.Repeat("0f", 64), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("JWT_SECRET", tc.secret)
			_, err := GetJWTSecret()
			if tc.ok && err != nil {
				t.Fatalf("expected secret to be accepted, got %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("expected secret to be rejected")
			}
			// startup uses the same check, so a weak secret stops the server from starting
			if (MustValidateJWTSecret() == nil) != tc.ok {
				t.Fatal("MustValidateJWTSecret disagrees with GetJWTSecret")
			}
		})
	}
}

func TestParseJWT_RefusesToVerifyWithWeakSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "short")
	if _, _, err := ParseJWT("a.b.c"); err == nil {
		t.Fatal("ParseJWT must fail when JWT_SECRET is too short")
	}
}
