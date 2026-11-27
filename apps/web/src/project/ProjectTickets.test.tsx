import { screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { chatRoutes, renderApp, type Routes } from "../test-utils";

const project = {
  id: "p1",
  workspace_id: "w1",
  name: "Website",
  description: "",
  status: "active",
  due_at: null,
  created_by: "u2",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
  archived_at: null,
  task_count: 0,
  ticket_count: 1,
};

const ticket = {
  id: "k1",
  key: "IT-0142",
  number: 142,
  queue_id: "q1",
  category_id: "c1",
  title: "Printer on fire",
  description: "",
  requester_id: "u1",
  assignee_id: null,
  status: "new",
  priority: "normal",
  source_channel_id: null,
  source_message_id: null,
  project_id: "p1",
  message_id: null,
  resolved_at: null,
  closed_at: null,
  created_at: "2026-01-01T09:00:00Z",
  updated_at: "2026-01-01T09:00:00Z",
};

function routes(tickets: unknown[], extra: Routes = {}): Routes {
  return {
    ...chatRoutes,
    "GET /api/v1/meta": () => ({ name: "samnak-chat", version: "x", modules: ["project", "task", "helpdesk"] }),
    "GET /api/v1/project/projects/p1": () => ({ project, columns: [] }),
    "GET /api/v1/helpdesk/tickets": () => ({ items: tickets, next_cursor: "" }),
    ...extra,
  };
}

afterEach(() => vi.unstubAllGlobals());

describe("project tickets", () => {
  it("lists the tickets the server returns for this project, with the project filter", async () => {
    const app = renderApp({ route: "/projects/p1?tab=tickets", routes: routes([ticket]) });

    expect(await screen.findByRole("link", { name: "IT-0142 · Printer on fire" })).toBeInTheDocument();
    const urls = app.fetch.mock.calls.map((c) => c[0] as string);
    expect(urls.some((url) => url.includes("/helpdesk/tickets") && url.includes("project_id=p1"))).toBe(true);
  });

  it("shows the same empty state when there is no visible ticket", async () => {
    renderApp({ route: "/projects/p1?tab=tickets", routes: routes([]) });

    expect(await screen.findByText("No ticket is linked that you can open.")).toBeInTheDocument();
  });
});
