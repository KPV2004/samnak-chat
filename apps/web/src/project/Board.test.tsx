import type { Task } from "@samnak/core";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { chatRoutes, renderApp, type Routes } from "../test-utils";
import { cardDropIndex } from "./Board";

const meta = { "GET /api/v1/meta": () => ({ name: "samnak-chat", version: "x", modules: ["project", "task"] }) };

const project = {
  id: "p1",
  workspace_id: "w1",
  name: "Website",
  description: "The company site",
  status: "active",
  due_at: null,
  created_by: "u2",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
  archived_at: null,
  task_count: 2,
  ticket_count: 1,
};

function column(id: string, name: string, position: number) {
  return { id, project_id: "p1", name, position, status_key: null, created_at: "2026-01-01T00:00:00Z" };
}

function task(id: string, title: string, columnId: string, position: number): Task {
  return {
    id,
    channel_id: "c1",
    message_id: null,
    source_message_id: null,
    title,
    description: "",
    creator_id: "u1",
    assignee_id: "u2",
    due_at: null,
    priority: "normal",
    status: "todo",
    project_id: "p1",
    project_column_id: columnId,
    project_position: position,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  };
}

const todo = column("c1", "To do", 0);
const doing = column("c2", "In progress", 1);
const cardA = task("t1", "First card", "c1", 0);
const cardB = task("t2", "Second card", "c1", 1);

function routes(extra: Routes = {}): Routes {
  return {
    ...chatRoutes,
    ...meta,
    "GET /api/v1/project/projects": () => ({ items: [project] }),
    "GET /api/v1/project/projects/p1": () => ({ project, columns: [todo, doing] }),
    "GET /api/v1/task/items": (_body, url) => {
      const column = new URL(url, "http://x").searchParams.get("project_column_id");
      return { items: column === "c2" ? [] : [cardA, cardB], next_cursor: null };
    },
    "GET /api/v1/task/items/t1": () => cardA,
    "POST /api/v1/task/items/t1/move": () => ({ ...cardA, project_column_id: "c2", project_position: 0 }),
    "POST /api/v1/project/projects/p1/columns": () => column("c3", "Done", 2),
    "DELETE /api/v1/project/projects/p1/columns/c1": () => ({ items: [doing] }),
    ...extra,
  };
}

afterEach(() => vi.unstubAllGlobals());

describe("project board", () => {
  it("lists the workspace projects from the API and opens one", async () => {
    const user = userEvent.setup();
    renderApp({ route: "/projects", routes: routes() });

    await user.click(await screen.findByRole("link", { name: /Website/ }));
    expect(await screen.findByRole("tab", { name: "Overview" })).toBeInTheDocument();
  });

  it("draws the columns and their cards in project position order", async () => {
    renderApp({ route: "/projects/p1?tab=board", routes: routes() });

    expect(await screen.findByRole("region", { name: "To do" })).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "In progress" })).toBeInTheDocument();
    const first = await screen.findByRole("button", { name: "First card" });
    const second = await screen.findByRole("button", { name: "Second card" });
    expect(first.compareDocumentPosition(second) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("moves a card with the keyboard: Space opens Move to…, and the choice posts the move", async () => {
    const user = userEvent.setup();
    const app = renderApp({ route: "/projects/p1?tab=board", routes: routes() });
    const card = await screen.findByRole("button", { name: "First card" });
    card.focus();
    fireEvent.keyDown(card, { key: " " });

    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Move to…")).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Position")).toHaveValue(1);
    await user.selectOptions(within(dialog).getByLabelText("Column"), "c2");
    await user.click(within(dialog).getByRole("button", { name: "Move" }));

    await waitFor(() => expect(app.called("POST /api/v1/task/items/t1/move")).toHaveLength(1));
    expect(app.called("POST /api/v1/task/items/t1/move")[0]!.body).toMatchObject({ column_id: "c2" });
  });

  it("adds a column through the API", async () => {
    const user = userEvent.setup();
    const app = renderApp({ route: "/projects/p1?tab=board", routes: routes() });

    await user.click(await screen.findByRole("button", { name: "Add column" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Column name"), "Done");
    await user.click(within(dialog).getByRole("button", { name: "Save" }));

    await waitFor(() => expect(app.called("POST /api/v1/project/projects/p1/columns")).toHaveLength(1));
    expect(app.called("POST /api/v1/project/projects/p1/columns")[0]!.body).toEqual({ name: "Done" });
  });

  it("has no project route or nav when the module is off", async () => {
    renderApp({ route: "/projects/p1", routes: { ...routes(), "GET /api/v1/meta": () => ({ name: "samnak-chat", version: "x", modules: ["task"] }) } });

    expect(await screen.findByRole("heading", { name: "Home" })).toBeInTheDocument();
    expect(screen.queryByRole("tab", { name: "Overview" })).not.toBeInTheDocument();
  });

  it("deletes a column and asks where its cards go", async () => {
    const user = userEvent.setup();
    const app = renderApp({ route: "/projects/p1?tab=board", routes: routes() });

    const menus = await screen.findAllByRole("button", { name: "Column options" });
    await user.click(menus[0]!);
    await user.click(await screen.findByRole("menuitem", { name: "Delete column" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByLabelText("Move its cards to")).toHaveValue("c2");
    await user.click(within(dialog).getByRole("button", { name: "Delete column" }));

    await waitFor(() =>
      expect(app.fetch.mock.calls.map((c) => c[0] as string).some((url) => url.includes("/columns/c1?target_column_id=c2"))).toBe(true),
    );
  });

  it("moves focus between cards with the arrow keys", async () => {
    renderApp({ route: "/projects/p1?tab=board", routes: routes() });
    const first = await screen.findByRole("button", { name: "First card" });
    const second = screen.getByRole("button", { name: "Second card" });
    first.focus();
    fireEvent.keyDown(first, { key: "ArrowDown" });
    expect(document.activeElement).toBe(second);
    fireEvent.keyDown(second, { key: "ArrowUp" });
    expect(document.activeElement).toBe(first);
  });

  it("links an existing task to a project and its first column (P-6)", async () => {
    const user = userEvent.setup();
    const loose = { ...cardA, project_id: null, project_column_id: null, project_position: null };
    const app = renderApp({
      route: "/projects/p1?tab=board&task=t1",
      routes: routes({
        "GET /api/v1/task/items/t1": () => loose,
        "PATCH /api/v1/task/items/t1": () => ({ ...loose, project_id: "p1", project_column_id: "c1", project_position: 0 }),
      }),
    });

    const projectSelect = await screen.findByLabelText("Project");
    await screen.findByRole("option", { name: "Website" });
    await user.selectOptions(projectSelect, "p1");
    // The first column of the chosen project is the default.
    expect(await screen.findByLabelText("Column")).toHaveValue("c1");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(app.called("PATCH /api/v1/task/items/t1")).toHaveLength(1));
    expect(app.called("PATCH /api/v1/task/items/t1")[0]!.body).toMatchObject({ project_id: "p1", project_column_id: "c1" });
  });

  it("unlinks a task from its project by clearing both fields (P-6)", async () => {
    const user = userEvent.setup();
    const app = renderApp({
      route: "/projects/p1?tab=board&task=t1",
      routes: routes({ "PATCH /api/v1/task/items/t1": () => ({ ...cardA, project_id: null, project_column_id: null }) }),
    });

    const projectSelect = await screen.findByLabelText("Project");
    await screen.findByRole("option", { name: "Website" });
    expect(projectSelect).toHaveValue("p1");
    await user.selectOptions(projectSelect, "");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(app.called("PATCH /api/v1/task/items/t1")).toHaveLength(1));
    expect(app.called("PATCH /api/v1/task/items/t1")[0]!.body).toMatchObject({ project_id: null, project_column_id: null });
  });

  it("computes the drop index for a downward drag inside the same column (F1)", () => {
    const third = task("t3", "Third card", "c1", 2);
    // Onto the next card while dragging down: after it, not at its old filtered index.
    expect(cardDropIndex([cardA, cardB, third], "t1", "t2")).toBe(1);
    // Onto a card above: before it.
    expect(cardDropIndex([cardA, cardB, third], "t3", "t2")).toBe(1);
    // Onto the column itself: at the end.
    expect(cardDropIndex([cardA, cardB, third], "t1", "col:c1")).toBe(2);
    // Across columns the other card keeps its place, so the moving card goes before it.
    expect(cardDropIndex([cardB, third], "t1", "t2")).toBe(0);
  });

  it("appends the next page of one column and says how many are loaded", async () => {
    const user = userEvent.setup();
    const third = task("t3", "Third card", "c1", 2);
    const app = renderApp({
      route: "/projects/p1?tab=board",
      routes: routes({
        "GET /api/v1/task/items": (_body, url) => {
          const params = new URL(url, "http://x").searchParams;
          if (params.get("project_column_id") !== "c1") return { items: [], next_cursor: null };
          return params.get("cursor") === "more"
            ? { items: [third], next_cursor: null }
            : { items: [cardA, cardB], next_cursor: "more" };
        },
      }),
    });

    expect(await screen.findByText("Showing 2 loaded tasks")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Load more tasks in To do" }));

    expect(await screen.findByRole("button", { name: "Third card" })).toBeInTheDocument();
    expect(screen.queryByText("Showing 2 loaded tasks")).not.toBeInTheDocument();
    expect(app.fetch.mock.calls.map((c) => c[0] as string).some((url) => url.includes("cursor=more"))).toBe(true);
  });

  it("lists a task file and saves an empty attachment set after removing it", async () => {
    const user = userEvent.setup();
    const withFile = {
      ...cardA,
      attachments: [{ id: "a1", file_name: "report.pdf", size: 1024, mime_type: "application/pdf" }],
    };
    const app = renderApp({
      route: "/projects/p1?tab=board&task=t1",
      routes: routes({
        "GET /api/v1/task/items/t1": () => withFile,
        "PATCH /api/v1/task/items/t1": () => ({ ...withFile, attachments: [] }),
      }),
    });

    expect(await screen.findByText("report.pdf")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Remove report.pdf" }));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Remove report.pdf" }));

    // Removing a saved file detaches it at once; Save then sends the same set.
    await waitFor(() => expect(app.called("PATCH /api/v1/task/items/t1")).toHaveLength(1));
    expect(app.called("PATCH /api/v1/task/items/t1")[0]!.body).toMatchObject({ attachment_ids: [] });
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(app.called("PATCH /api/v1/task/items/t1").length).toBeGreaterThanOrEqual(1));
  });

  it("opens an archived board read-only: banner, no add or column controls", async () => {
    const archived = { ...project, archived_at: "2026-01-02T00:00:00Z" };
    renderApp({
      route: "/projects/p1?tab=board",
      routes: routes({ "GET /api/v1/project/projects/p1": () => ({ project: archived, columns: [todo, doing] }) }),
    });

    expect(await screen.findByText("This project is archived. The board is read-only.")).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "First card" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Add task" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Add column" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "New task" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Column options" })).not.toBeInTheDocument();

    // Space opens Move to… only on a writable board (P5 review F2).
    const card = screen.getByRole("button", { name: "First card" });
    card.focus();
    fireEvent.keyDown(card, { key: " " });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("changes status from the task sheet without sending the old column (B2)", async () => {
    const user = userEvent.setup();
    const app = renderApp({
      route: "/projects/p1?tab=board&task=t1",
      routes: routes({ "PATCH /api/v1/task/items/t1": () => ({ ...cardA, status: "done" }) }),
    });

    const status = await screen.findByRole("combobox", { name: "Status" });
    await user.selectOptions(status, "done");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(app.called("PATCH /api/v1/task/items/t1")).toHaveLength(1));
    const body = app.called("PATCH /api/v1/task/items/t1")[0]!.body as Record<string, unknown>;
    expect(body.status).toBe("done");
    expect(body).not.toHaveProperty("project_id");
    expect(body).not.toHaveProperty("project_column_id");
  });

  it("binds a column to a status from its menu", async () => {
    const user = userEvent.setup();
    const app = renderApp({
      route: "/projects/p1?tab=board",
      routes: routes({
        "PATCH /api/v1/project/projects/p1/columns/c2": () => ({ ...doing, status_key: "doing" }),
      }),
    });

    const menus = await screen.findAllByRole("button", { name: "Column options" });
    await user.click(menus[1]!);
    await user.click(await screen.findByRole("menuitem", { name: "Linked status" }));
    const dialog = await screen.findByRole("dialog");
    await user.selectOptions(within(dialog).getByRole("combobox", { name: "Linked status" }), "doing");
    await user.click(within(dialog).getByRole("button", { name: "Save" }));

    await waitFor(() => expect(app.called("PATCH /api/v1/project/projects/p1/columns/c2")).toHaveLength(1));
    expect(app.called("PATCH /api/v1/project/projects/p1/columns/c2")[0]!.body).toEqual({ status_key: "doing" });
  });

  it("shows the new status after moving a card into a bound column", async () => {
    const user = userEvent.setup();
    let moved = false;
    const app = renderApp({
      route: "/projects/p1?tab=board",
      routes: routes({
        "GET /api/v1/project/projects/p1": () => ({
          project,
          columns: [todo, { ...doing, status_key: "doing" }],
        }),
        "GET /api/v1/task/items": (_body, url) => {
          const column = new URL(url, "http://x").searchParams.get("project_column_id");
          if (column === "c2") return { items: moved ? [{ ...cardA, project_column_id: "c2", project_position: 0, status: "doing" }] : [], next_cursor: null };
          return { items: moved ? [] : [cardA, cardB], next_cursor: null };
        },
        "POST /api/v1/task/items/t1/move": () => {
          moved = true;
          return { ...cardA, project_column_id: "c2", project_position: 0, status: "doing" };
        },
      }),
    });

    const card = await screen.findByRole("button", { name: "First card" });
    card.focus();
    fireEvent.keyDown(card, { key: " " });
    const dialog = await screen.findByRole("dialog");
    await user.selectOptions(within(dialog).getByLabelText("Column"), "c2");
    expect(within(dialog).getByText(/This column is linked to “Doing”/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Move" }));

    expect(await screen.findByText("Doing")).toBeInTheDocument();
    expect(app.called("POST /api/v1/task/items/t1/move")).toHaveLength(1);
  });

  it("moves the card to the bound column after a status change in the task sheet", async () => {
    const user = userEvent.setup();
    let moved = false;
    const app = renderApp({
      route: "/projects/p1?tab=board&task=t1",
      routes: routes({
        "GET /api/v1/project/projects/p1": () => ({
          project,
          columns: [todo, { ...doing, status_key: "doing" }],
        }),
        "GET /api/v1/task/items": (_body, url) => {
          const column = new URL(url, "http://x").searchParams.get("project_column_id");
          if (column === "c2") return { items: moved ? [{ ...cardA, project_column_id: "c2", project_position: 0, status: "doing" }] : [], next_cursor: null };
          return { items: moved ? [] : [cardA], next_cursor: null };
        },
        "GET /api/v1/task/items/t1": () => cardA,
        "PATCH /api/v1/task/items/t1": () => {
          moved = true;
          return { ...cardA, project_column_id: "c2", project_position: 0, status: "doing" };
        },
      }),
    });

    await user.selectOptions(await screen.findByRole("combobox", { name: "Status" }), "doing");
    await user.click(screen.getByRole("button", { name: "Save" }));

    const done = await screen.findByRole("region", { name: "In progress" });
    expect(await within(done).findByRole("button", { name: "First card" })).toBeInTheDocument();
    expect(within(done).getByText("Doing")).toBeInTheDocument();
    expect(app.called("PATCH /api/v1/task/items/t1")).toHaveLength(1);
  });
});
