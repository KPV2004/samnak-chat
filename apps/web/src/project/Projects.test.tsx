import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { chatRoutes, renderApp, type Routes } from "../test-utils";

const project = {
  id: "p1",
  workspace_id: "w1",
  name: "Website",
  description: "The company site",
  status: "active",
  due_at: null,
  created_by: "u1",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
  archived_at: null,
  task_count: 2,
  ticket_count: 0,
};
const archived = { ...project, archived_at: "2026-01-02T00:00:00Z" };

function routes(extra: Routes = {}): Routes {
  return {
    ...chatRoutes,
    "GET /api/v1/meta": () => ({ name: "samnak-chat", version: "x", modules: ["project", "task", "helpdesk"] }),
    "GET /api/v1/project/projects": (_body, url) => ({
      items: new URL(url, "http://x").searchParams.get("archived") === "archived" ? [archived] : [project],
    }),
    "DELETE /api/v1/project/projects/p1": () => undefined,
    "POST /api/v1/project/projects/p1/restore": () => undefined,
    ...extra,
  };
}

afterEach(() => vi.unstubAllGlobals());

describe("projects list", () => {
  it("shows the counts from the list response without asking per card", async () => {
    const app = renderApp({ route: "/projects", routes: routes() });

    expect(await screen.findByText("2 tasks · 0 tickets")).toBeInTheDocument();
    const urls = app.fetch.mock.calls.map((c) => c[0] as string);
    const projectUrls = urls.filter((url) => url.startsWith("/api/v1/project/projects"));
    expect(projectUrls).toHaveLength(1);
    expect(projectUrls[0]).toContain("with_counts=true");
  });

  it("archives from the card, lists the archived project and restores it", async () => {
    const user = userEvent.setup();
    const app = renderApp({ route: "/projects", routes: routes() });

    await user.click(await screen.findByRole("button", { name: "Archive" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Archive Website?")).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Archive" }));

    await waitFor(() => expect(app.called("DELETE /api/v1/project/projects/p1")).toHaveLength(1));

    await user.click(screen.getByRole("tab", { name: "Archived" }));
    expect(await screen.findByRole("button", { name: "Restore" })).toBeInTheDocument();
    const urls = app.fetch.mock.calls.map((c) => c[0] as string);
    expect(urls.some((url) => url.includes("archived=archived"))).toBe(true);

    await user.click(screen.getByRole("button", { name: "Restore" }));
    await waitFor(() => expect(app.called("POST /api/v1/project/projects/p1/restore")).toHaveLength(1));
  });
});
