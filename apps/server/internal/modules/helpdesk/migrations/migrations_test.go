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

	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/helpdesk"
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

// TestProjectActionDownFoldsRows proves the down step of the project_changed
// action keeps the data: rows are folded into priority_changed before the old
// constraint returns.
func TestProjectActionDownFoldsRows(t *testing.T) {
	ctx := context.Background()
	db := start(t)
	if err := migrations.Run(ctx, db, "helpdesk", helpdesk.Migrations); err != nil {
		t.Fatal(err)
	}
	var queue, category, ticket, history string
	if err := db.QueryRow(`INSERT INTO helpdesk_queues (id, workspace_id, name, prefix, next_number, created_at, updated_at)
		VALUES (gen_random_uuid(), gen_random_uuid(), 'IT', 'IT', 1, now(), now()) RETURNING id::text`).Scan(&queue); err != nil {
		t.Fatal(err)
	}
	_ = queue
	if err := db.QueryRow(`INSERT INTO helpdesk_categories (id, workspace_id, queue_id, name, created_at)
		VALUES (gen_random_uuid(), gen_random_uuid(), $1, 'Hardware', now()) RETURNING id::text`, queue).Scan(&category); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO helpdesk_tickets (id, workspace_id, queue_id, category_id, number, title, requester_id, created_at, updated_at)
		VALUES (gen_random_uuid(), gen_random_uuid(), $1, $2, 1, 'Printer', gen_random_uuid(), now(), now()) RETURNING id::text`, queue, category).Scan(&ticket); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO helpdesk_history (id, ticket_id, actor_id, action, at)
		VALUES (gen_random_uuid(), $1, gen_random_uuid(), 'project_changed', now()) RETURNING id::text`, ticket).Scan(&history); err != nil {
		t.Fatal(err)
	}

	raw, err := helpdesk.Migrations.ReadFile("helpdesk/00003_helpdesk_project_action.sql")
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
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("down statement %q: %v", stmt, err)
		}
	}
	var action string
	if err := db.QueryRow(`SELECT action FROM helpdesk_history WHERE id = $1`, history).Scan(&action); err != nil {
		t.Fatal(err)
	}
	if action != "priority_changed" {
		t.Fatalf("action = %q, want priority_changed", action)
	}
}
