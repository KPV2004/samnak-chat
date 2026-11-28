package migrations_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/project"
	"github.com/KPV2004/samnak-chat/apps/server/internal/platform/database/migrations"
)

func start(t *testing.T) *sql.DB {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test in -short mode")
	}
	if _, err := os.Stat("/var/run/docker.sock"); err != nil && os.Getenv("DOCKER_HOST") == "" {
		t.Skip("skipping integration test: Docker is not available")
	}
	ctx := context.Background()
	c, err := tcpostgres.Run(ctx, "postgres:17-alpine",
		tcpostgres.WithDatabase("test"), tcpostgres.WithUsername("test"), tcpostgres.WithPassword("test"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2)),
	)
	if err != nil {
		t.Skipf("skipping integration test: cannot start postgres container: %v", err)
	}
	t.Cleanup(func() { _ = testcontainers.TerminateContainer(c) })
	url, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// TestStatusColumnDownKeepsEditedKeys proves the down step of 00004 clears
// only the default keys the backfill wrote; a key the user changed stays.
func TestStatusColumnDownKeepsEditedKeys(t *testing.T) {
	ctx := context.Background()
	db := start(t)
	if err := migrations.Run(ctx, db, "project", project.Migrations); err != nil {
		t.Fatal(err)
	}
	var ws, proj string
	if err := db.QueryRow(`INSERT INTO project_projects (id, workspace_id, name, created_by)
		VALUES (gen_random_uuid(), gen_random_uuid(), 'Board', gen_random_uuid()) RETURNING workspace_id::text`).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	_ = ws
	if err := db.QueryRow(`SELECT id::text FROM project_projects LIMIT 1`).Scan(&proj); err != nil {
		t.Fatal(err)
	}
	for i, col := range []struct {
		name string
		key  string
		pos  int
	}{{"To do", "todo", 0}, {"Review", "doing", 1}, {"Done", "todo", 2}} {
		if _, err := db.Exec(`INSERT INTO project_columns (id, project_id, name, position, status_key, created_at)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, now())`, proj, col.name, i, col.key); err != nil {
			t.Fatal(err)
		}
	}

	raw, err := project.Migrations.ReadFile("project/00004_project_column_status.sql")
	if err != nil {
		t.Fatal(err)
	}
	down := string(raw)
	if i := strings.Index(down, "-- +goose Down"); i >= 0 {
		down = down[i:]
	}
	var lines []string
	for _, line := range strings.Split(down, "\n") {
		if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "--") || trimmed == "" {
			continue
		}
		lines = append(lines, line)
	}
	for _, stmt := range strings.Split(strings.Join(lines, "\n"), ";") {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("down statement %q: %v", stmt, err)
		}
	}

	rows, err := db.Query(`SELECT name, status_key FROM project_columns ORDER BY position`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	want := []struct {
		name string
		key  sql.NullString
	}{
		{"To do", sql.NullString{}},
		{"Review", sql.NullString{String: "doing", Valid: true}},
		{"Done", sql.NullString{String: "todo", Valid: true}},
	}
	i := 0
	for rows.Next() {
		var name string
		var key sql.NullString
		if err := rows.Scan(&name, &key); err != nil {
			t.Fatal(err)
		}
		if i >= len(want) || name != want[i].name || key.Valid != (want[i].key.String != "") || key.String != want[i].key.String {
			t.Fatalf("row %d = %s/%v, want %+v", i, name, key, want[i])
		}
		i++
	}
	if i != len(want) {
		t.Fatalf("rows = %d, want %d", i, len(want))
	}
}
