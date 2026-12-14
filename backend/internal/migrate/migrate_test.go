package migrate

import (
	"io/fs"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/migrations"
)

func TestEmbeddedMigrationsHaveMatchingUpAndDownPairs(t *testing.T) {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatalf("read embedded migrations: %v", err)
	}

	ups := map[string]bool{}
	downs := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".sql") {
			continue
		}
		if strings.HasSuffix(name, ".up.sql") {
			ups[strings.TrimSuffix(name, ".up.sql")] = true
		} else if strings.HasSuffix(name, ".down.sql") {
			downs[strings.TrimSuffix(name, ".down.sql")] = true
		} else {
			t.Fatalf("unexpected migration filename %q: must end in .up.sql or .down.sql", name)
		}

		content, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if len(strings.TrimSpace(string(content))) == 0 {
			t.Fatalf("migration %s must not be empty", name)
		}
	}

	if len(ups) < 2 {
		t.Fatalf("expected at least 2 migrations, got %d", len(ups))
	}
	for base := range ups {
		if !downs[base] {
			t.Fatalf("migration %s missing matching .down.sql", base)
		}
	}
	for base := range downs {
		if !ups[base] {
			t.Fatalf("down migration %s missing matching .up.sql", base)
		}
	}
}

func TestLiveDatabaseMigrationRoundTrip(t *testing.T) {
	if os.Getenv("RUN_DB_TESTS") != "1" {
		t.Skip("set RUN_DB_TESTS=1 with TEST_DB_* env vars to run live MySQL/MariaDB migration test")
	}

	port := 3306
	if p := os.Getenv("TEST_DB_PORT"); p != "" {
		parsed, err := strconv.Atoi(p)
		if err != nil {
			t.Fatalf("invalid TEST_DB_PORT: %v", err)
		}
		port = parsed
	}
	host := os.Getenv("TEST_DB_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	dbName := os.Getenv("TEST_MIGRATE_DB_NAME")
	if dbName == "" {
		dbName = os.Getenv("TEST_DB_NAME")
	}
	if dbName == "" {
		dbName = "test_macwell_seo_migrate"
	}
	user := os.Getenv("TEST_DB_USER")

	cfg := config.Config{
		DBHost:     host,
		DBPort:     port,
		DBName:     dbName,
		DBUser:     user,
		DBPassword: os.Getenv("TEST_DB_PASSWORD"),
		DBTLSMode:  "false",
	}

	entries, _ := fs.ReadDir(migrations.FS, ".")
	expectedVersion := uint(0)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".up.sql") {
			expectedVersion++
		}
	}

	// Ensure clean baseline, migrate up, verify version, roll back all steps, and re-apply.
	_ = DownSteps(cfg, 20)
	if err := Up(cfg); err != nil {
		t.Fatalf("Up failed: %v", err)
	}
	v, dirty, err := Version(cfg)
	if err != nil || dirty || v != expectedVersion {
		t.Fatalf("unexpected migration version after Up: v=%d expected=%d dirty=%v err=%v", v, expectedVersion, dirty, err)
	}

	if err := DownSteps(cfg, int(expectedVersion)); err != nil { // #nosec G115 -- small bounded file count
		t.Fatalf("DownSteps failed: %v", err)
	}
	v, dirty, err = Version(cfg)
	if err != nil || dirty || v != 0 {
		t.Fatalf("unexpected migration version after Down: v=%d dirty=%v err=%v", v, dirty, err)
	}

	if err := Up(cfg); err != nil {
		t.Fatalf("re-Up failed: %v", err)
	}

	var keys []string
	for _, e := range entries {
		keys = append(keys, e.Name())
	}
	sort.Strings(keys)
}
