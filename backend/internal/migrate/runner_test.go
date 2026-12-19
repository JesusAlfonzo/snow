package migrate

import (
	"strings"
	"testing"

	"snow/backend/db"
)

func TestLoadUpMigrations_OrderedAndUpOnly(t *testing.T) {
	files, err := LoadUpMigrations(db.MigrationsFS, "migrations")
	if err != nil {
		t.Fatalf("unexpected error loading embedded migrations: %v", err)
	}
	if len(files) < 4 {
		t.Fatalf("expected at least 4 up migrations (000001..000004), got %d", len(files))
	}

	expectedPrefixes := []string{"000001_", "000002_", "000003_", "000004_"}
	for i, prefix := range expectedPrefixes {
		if !strings.HasPrefix(files[i].Version, prefix) {
			t.Fatalf("migration[%d] = %q, expected prefix %q", i, files[i].Version, prefix)
		}
		if strings.TrimSpace(files[i].SQL) == "" {
			t.Fatalf("migration %q has empty SQL", files[i].Version)
		}
		// Guardrail: never embed DROP TABLE in .up.sql migrations
		if strings.Contains(strings.ToUpper(files[i].SQL), "DROP TABLE") {
			t.Fatalf("migration %q contains destructive DROP TABLE", files[i].Version)
		}
	}
}
