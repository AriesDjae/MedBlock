package config

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"be/utils"
)

var envReadPattern = regexp.MustCompile(`(?:os\.Getenv|os\.LookupEnv|GetEnv)\("([A-Za-z_][A-Za-z0-9_]*)"`)

// readEnvExample returns the variables .env.example assigns, with their placeholder values.
func readEnvExample(t *testing.T) map[string]string {
	t.Helper()
	f, err := os.Open(filepath.Join("..", ".env.example"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	vars := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf(".env.example line without '=': %q", line)
		}
		vars[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return vars
}

// Every variable the backend reads must be documented in .env.example, so a fresh setup does
// not silently run without a required secret.
func TestEnvExampleListsEveryVariableTheCodeReads(t *testing.T) {
	documented := readEnvExample(t)
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "logs" || d.Name() == "data") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range envReadPattern.FindAllStringSubmatch(string(src), -1) {
			name := m[1]
			if name != strings.ToUpper(name) {
				continue // lowercase Pinata fallbacks; the uppercase names are documented
			}
			if _, ok := documented[name]; !ok {
				t.Errorf("%s reads %s, which is missing from .env.example", path, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The example must hold placeholders, not values the server would accept as real secrets.
func TestEnvExamplePlaceholdersAreRejected(t *testing.T) {
	vars := readEnvExample(t)
	for _, k := range []string{"JWT_SECRET", "ENCRYPTION_KEY"} {
		if _, ok := vars[k]; !ok {
			t.Fatalf(".env.example must list %s", k)
		}
	}

	t.Setenv("JWT_SECRET", vars["JWT_SECRET"])
	if _, err := utils.GetJWTSecret(); err == nil {
		t.Error("the JWT_SECRET placeholder in .env.example must not be accepted as a secret")
	}
	t.Setenv("ENCRYPTION_KEY", vars["ENCRYPTION_KEY"])
	if _, err := utils.LoadEncryptionKey(); err == nil {
		t.Error("the ENCRYPTION_KEY placeholder in .env.example must not be accepted as a key")
	}
	for _, k := range []string{"PINATA_JWT", "PINATA_API_KEY", "PINATA_SECRET_API_KEY", "RPC_URL"} {
		if v := vars[k]; v != "" && !(strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">")) {
			t.Errorf("%s in .env.example must be empty or a <placeholder>", k)
		}
	}
}
