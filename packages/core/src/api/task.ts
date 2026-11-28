// Task types come from the server's OpenAPI document (npm run gen:api); this
// file re-exports them under stable names and holds the calls, the way m3.ts
// does.
import type { ApiClient } from "./client";
import type { components, paths } from "./schema";

type Schemas = components["schemas"];

export type Task = Schemas["Task"];
export type TaskStatus = Task["status"];
export type TaskPriority = Task["priority"];
export type TaskPage = Schemas["TaskPage"];
export type CreateTaskInput = Schemas["CreateTaskRequest"];
export type UpdateTaskInput = Schemas["UpdateTaskRequest"];
export type MoveTaskInput = Schemas["MoveInputBody"];
export type TaskFile = Schemas["TaskFile"];
export type TaskUpload = Schemas["TaskUpload"];
export type TaskUploadInput = Schemas["UploadInputBody1"];
export interface TaskUploadTicket {
  attachment_id: string;
  upload: TaskUpload;
}
export interface TaskAttachmentUrl {
  url: string;
  expires_at: string;
}

type Query = NonNullable<paths["/task/items"]["get"]["parameters"]["query"]>;
export type TaskDue = NonNullable<Query["due"]>;

export interface ListTasksParams {
  /** `me` keeps the tasks assigned to the caller. */
  assignee?: Query["assignee"];
  /** `me` keeps the tasks the caller created. */
  creator?: Query["creator"];
  status?: TaskStatus[];
  channel_id?: string;
  /** Only cards of this board. */
  project_id?: string;
  /** Only cards in this column. */
  project_column_id?: string;
  due?: TaskDue;
  /** `next_cursor` of the previous page. */
  cursor?: string;
  /** 1 to 100. */
  limit?: number;
}

export interface TaskApi {
  listTasks(params?: ListTasksParams): Promise<TaskPage>;
  createTask(input: CreateTaskInput): Promise<Task>;
  getTask(id: string): Promise<Task>;
  /** Only the fields given change; `null` clears `assignee_id` and `due_at`. */
  updateTask(id: string, patch: UpdateTaskInput): Promise<Task>;
  /** Moves a card to a column at a 0-based position; past the end appends. */
  moveTask(id: string, input: MoveTaskInput): Promise<Task>;
  /** Presigns one upload; then PUT the file bytes to `upload.url`, then pass its id in attachment_ids. */
  requestUpload(input: TaskUploadInput): Promise<TaskUploadTicket>;
  /** A short-lived download URL; only for a task file the caller may read, or their unused upload. */
  getAttachmentUrl(id: string): Promise<TaskAttachmentUrl>;
}

const base = "/api/v1/task";
const enc = encodeURIComponent;
const json = { "Content-Type": "application/json" };

export function createTaskApi(client: ApiClient): TaskApi {
  return {
    listTasks(params = {}) {
      // Listed in the order of `ListTasksParams`, so the query string is stable.
      const qs = Object.entries({
        assignee: params.assignee,
        creator: params.creator,
        status: params.status?.join(","),
        channel_id: params.channel_id,
        project_id: params.project_id,
        project_column_id: params.project_column_id,
        due: params.due,
        cursor: params.cursor,
        limit: params.limit,
      })
        .filter(([, value]) => value !== undefined && value !== "")
        .map(([key, value]) => `${key}=${enc(String(value))}`)
        .join("&");
      return client.request(`${base}/items${qs ? `?${qs}` : ""}`);
    },
    createTask: (input) => client.request(`${base}/items`, { method: "POST", headers: json, body: JSON.stringify(input) }),
    getTask: (id) => client.request(`${base}/items/${enc(id)}`),
    updateTask: (id, patch) =>
      client.request(`${base}/items/${enc(id)}`, { method: "PATCH", headers: json, body: JSON.stringify(patch) }),
    moveTask: (id, input) =>
      client.request(`${base}/items/${enc(id)}/move`, { method: "POST", headers: json, body: JSON.stringify(input) }),
    requestUpload: (input) => client.request(`${base}/uploads`, { method: "POST", headers: json, body: JSON.stringify(input) }),
    getAttachmentUrl: (id) => client.request(`${base}/attachments/${enc(id)}`),
  };
}
