package acceptance

import (
	"net/http"
	"testing"
)

// TestTicketProjectLink checks the P5 ticket-to-board link end to end: only
// agents and admins may link, the list filters by board, the requester keeps
// visibility, and counts follow what the viewer may see.
func TestTicketProjectLink(t *testing.T) {
	pool := testPool(t)
	rdb := testRedis(t)
	in := newInstanceWith(t, pool, rdb, allModulesConfig(testStorage(t)))
	c := client{t: t, url: in.url}

	alice := c.signUp("alice") // owner
	ada := c.signUp("ada")     // agent of the IT queue
	rita := c.signUp("rita")   // requester
	ben := c.signUp("ben")     // plain member
	ws := c.createWorkspace(alice)
	for _, u := range []user{ada, rita, ben} {
		c.addMember(alice, ws, u)
	}
	agents := c.createChannel(alice, ws, unique("p5-agents"), []string{ada.id})
	queue := c.createQueue(alice, ws, "IT", "IT", agents)
	category := c.createCategory(alice, ws, queue, "Hardware")
	c.setQueueAgents(alice, ws, queue, []string{ada.id})

	board := c.want(c.do("POST", "/project/projects", call{token: alice.access, workspace: ws, body: map[string]any{"name": "Service desk"}}), 201)
	project, _ := board.Body["project"].(map[string]any)
	projectID, _ := project["id"].(string)
	if projectID == "" {
		t.Fatal("no project id")
	}

	// A requester who is not an agent may not link.
	if r := c.do("POST", "/helpdesk/tickets", call{token: rita.access, workspace: ws, body: map[string]any{
		"category_id": category, "title": "Printer", "project_id": projectID,
	}}); r.Status != http.StatusForbidden {
		t.Fatalf("requester link = %d %s, want 403", r.Status, r.Body)
	}

	// An agent may link.
	ticket := c.want(c.do("POST", "/helpdesk/tickets", call{token: ada.access, workspace: ws, body: map[string]any{
		"category_id": category, "title": "Printer", "project_id": projectID,
	}}), 201)
	if got, _ := ticket.Body["project_id"].(string); got != projectID {
		t.Fatalf("project_id = %q", got)
	}
	ticketID, _ := ticket.Body["id"].(string)

	// An agent links a ticket the requester opened; the requester then sees it
	// in the board filter, a plain member does not.
	own := c.want(c.do("POST", "/helpdesk/tickets", call{token: rita.access, workspace: ws, body: map[string]any{
		"category_id": category, "title": "Own ticket",
	}}), 201)
	ownID, _ := own.Body["id"].(string)
	c.want(c.do("PATCH", "/helpdesk/tickets/"+ownID, call{token: ada.access, workspace: ws, body: map[string]any{"project_id": projectID}}), 200)
	list := c.want(c.do("GET", "/helpdesk/tickets?project_id="+projectID, call{token: rita.access, workspace: ws}), 200)
	items, _ := list.Body["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("requester list = %d items, want 1", len(items))
	}
	if r := c.do("GET", "/helpdesk/tickets/"+ticketID, call{token: ben.access, workspace: ws}); r.Status != 404 {
		t.Fatalf("plain member get = %d, want 404", r.Status)
	}

	// Counts: the board detail always counts, the list only when asked.
	detail := c.want(c.do("GET", "/project/projects/"+projectID, call{token: ada.access, workspace: ws}), 200)
	if got, _ := detail.Body["project"].(map[string]any)["ticket_count"].(float64); got != 2 {
		t.Fatalf("ticket_count = %v, want 1", detail.Body["project"])
	}
	plain := c.want(c.do("GET", "/project/projects", call{token: ada.access, workspace: ws}), 200)
	first, _ := plain.Body["items"].([]any)
	if len(first) != 1 {
		t.Fatalf("projects = %v", plain.Body)
	}
	if got, ok := first[0].(map[string]any)["task_count"]; !ok || got.(float64) != 0 {
		t.Fatalf("task_count without with_counts = %v, want 0", first[0])
	}

	// Clearing the link is an edit; a requester may not do it.
	if r := c.do("PATCH", "/helpdesk/tickets/"+ticketID, call{token: rita.access, workspace: ws, body: map[string]any{"project_id": nil}}); r.Status != 403 && r.Status != 404 {
		t.Fatalf("requester unlink = %d, want 403/404", r.Status)
	}
	cleared := c.want(c.do("PATCH", "/helpdesk/tickets/"+ticketID, call{token: ada.access, workspace: ws, body: map[string]any{"project_id": nil}}), 200)
	if got := cleared.Body["project_id"]; got != nil {
		t.Fatalf("after clear project_id = %v", got)
	}
}

// TestGuestSeesBoardsWithTheirTickets proves the F1 guest rule includes boards
// where the guest is an agent of the ticket's queue.
func TestGuestSeesBoardsWithTheirTickets(t *testing.T) {
	pool := testPool(t)
	rdb := testRedis(t)
	in := newInstanceWith(t, pool, rdb, allModulesConfig(testStorage(t)))
	c := client{t: t, url: in.url}

	alice := c.signUp("alice")
	rita := c.signUp("rita")
	guest := c.signUp("guest")
	ws := c.createWorkspace(alice)
	c.addMember(alice, ws, rita)

	// Invite the guest with the guest role.
	invite := c.want(c.do("POST", "/workspace/invites", call{token: alice.access, workspace: ws,
		body: map[string]any{"email": guest.email, "role": "guest"}}), 201)
	c.want(c.do("POST", "/workspace/invites/accept", call{token: guest.access,
		body: map[string]any{"token": invite.str("token")}}), 200)

	agents := c.createChannel(alice, ws, unique("p5-guest-agents"), nil)
	queue := c.createQueue(alice, ws, "IT", "IT", agents)
	category := c.createCategory(alice, ws, queue, "Hardware")
	c.setQueueAgents(alice, ws, queue, []string{guest.id})

	board := c.want(c.do("POST", "/project/projects", call{token: alice.access, workspace: ws, body: map[string]any{"name": "Guest board"}}), 201)
	project, _ := board.Body["project"].(map[string]any)
	projectID, _ := project["id"].(string)
	c.want(c.do("POST", "/project/projects", call{token: alice.access, workspace: ws, body: map[string]any{"name": "Hidden board"}}), 201)

	ticket := c.want(c.do("POST", "/helpdesk/tickets", call{token: rita.access, workspace: ws, body: map[string]any{
		"category_id": category, "title": "Printer",
	}}), 201)
	ticketID, _ := ticket.Body["id"].(string)
	c.want(c.do("PATCH", "/helpdesk/tickets/"+ticketID, call{token: alice.access, workspace: ws, body: map[string]any{"project_id": projectID}}), 200)

	list := c.want(c.do("GET", "/project/projects", call{token: guest.access, workspace: ws}), 200)
	items, _ := list.Body["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("guest boards = %d, want 1: %s", len(items), list.Body)
	}
	if got, _ := items[0].(map[string]any)["id"].(string); got != projectID {
		t.Fatalf("guest board = %s, want %s", got, projectID)
	}
}
