// Project boards come from the server's OpenAPI document (npm run gen:api), the
// way task.ts re-exports its own types.
import type { ApiClient } from "./client";
import type { components, paths } from "./schema";

type Schemas = components["schemas"];

export type Project = Schemas["Project"];
export type ProjectStatus = Project["status"];
export type Board = Schemas["Board"];
export type Column = Schemas["Column"];
export type ProjectPage = Schemas["ListOutputBody"];
export type CreateProjectInput = Schemas["CreateRequest"];
export type UpdateProjectInput = Schemas["UpdateRequest"];
export type CreateColumnInput = Schemas["AddColumnRequest"];
export type UpdateColumnInput = Schemas["UpdateColumnRequest"];

type ListQuery = NonNullable<paths["/project/projects"]["get"]["parameters"]["query"]>;

export interface ListProjectsParams {
  status?: NonNullable<ListQuery["status"]>;
  /** active (default) hides archived boards; all shows both. */
  archived?: NonNullable<ListQuery["archived"]>;
  /** Ask for task_count/ticket_count on each row; the board response always carries them. */
  with_counts?: boolean;
}

export interface ProjectApi {
  listProjects(params?: ListProjectsParams): Promise<ProjectPage>;
  createProject(input: CreateProjectInput): Promise<Board>;
  /** A board with its columns, in order. */
  getProject(id: string): Promise<Board>;
  updateProject(id: string, patch: UpdateProjectInput): Promise<Project>;
  /** Archives the board; the server keeps its rows. Idempotent. */
  archiveProject(id: string): Promise<void>;
  /** Brings an archived board back; idempotent. */
  restoreProject(id: string): Promise<void>;
  createColumn(id: string, input: CreateColumnInput): Promise<Column>;
  updateColumn(id: string, columnId: string, patch: UpdateColumnInput): Promise<Column>;
  /** `ids` must name every column of the board exactly once. */
  reorderColumns(id: string, ids: string[]): Promise<{ items: Column[] }>;
  /** Deletes a column; its cards move to `targetColumnId`, else the first remaining column. */
  deleteColumn(id: string, columnId: string, targetColumnId?: string): Promise<{ items: Column[] }>;
}

const base = "/api/v1/project";
const enc = encodeURIComponent;
const json = { "Content-Type": "application/json" };
const noContent = () => undefined;

export function createProjectApi(client: ApiClient): ProjectApi {
  return {
    listProjects(params = {}) {
      const qs = Object.entries({
        status: params.status,
        archived: params.archived,
        with_counts: params.with_counts === true ? "true" : undefined,
      })
        .filter(([, value]) => value !== undefined && value !== "")
        .map(([key, value]) => `${key}=${enc(String(value))}`)
        .join("&");
      return client.request(`${base}/projects${qs ? `?${qs}` : ""}`);
    },
    createProject: (input) => client.request(`${base}/projects`, { method: "POST", headers: json, body: JSON.stringify(input) }),
    getProject: (id) => client.request(`${base}/projects/${enc(id)}`),
    updateProject: (id, patch) =>
      client.request(`${base}/projects/${enc(id)}`, { method: "PATCH", headers: json, body: JSON.stringify(patch) }),
    archiveProject: (id) => client.request(`${base}/projects/${enc(id)}`, { method: "DELETE" }).then(noContent),
    restoreProject: (id) => client.request(`${base}/projects/${enc(id)}/restore`, { method: "POST" }).then(noContent),
    createColumn: (id, input) =>
      client.request(`${base}/projects/${enc(id)}/columns`, { method: "POST", headers: json, body: JSON.stringify(input) }),
    updateColumn: (id, columnId, patch) =>
      client.request(`${base}/projects/${enc(id)}/columns/${enc(columnId)}`, {
        method: "PATCH",
        headers: json,
        body: JSON.stringify(patch),
      }),
    reorderColumns: (id, ids) =>
      client.request(`${base}/projects/${enc(id)}/columns`, {
        method: "PUT",
        headers: json,
        body: JSON.stringify({ columns: ids.map((columnId) => ({ id: columnId })) }),
      }),
    deleteColumn: (id, columnId, targetColumnId) =>
      client.request(
        `${base}/projects/${enc(id)}/columns/${enc(columnId)}${
          targetColumnId ? `?target_column_id=${enc(targetColumnId)}` : ""
        }`,
        { method: "DELETE" },
      ),
  };
}
