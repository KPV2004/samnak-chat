import { createProjectApi, createTaskApi, type Board, type Column, type Project, type TaskPage } from "@samnak/core";
import { useInfiniteQuery, useQuery, type InfiniteData, type QueryClient } from "@tanstack/react-query";
import { useMemo } from "react";
import { useSession, useSessionState } from "../state/session";

/** The project and task calls, on the session's authenticated client. */
export function useProjectApi() {
  const session = useSession();
  return useMemo(() => createProjectApi(session.client), [session]);
}

export function useTaskApiForBoard() {
  const session = useSession();
  return useMemo(() => createTaskApi(session.client), [session]);
}

export type ProjectFilter = "all" | "archived";

/** The list carries both counts; the app never asks per card. */
export function useProjects(filter: ProjectFilter, enabled = true) {
  const api = useProjectApi();
  const { workspaceId } = useSessionState();
  return useQuery<Project[]>({
    queryKey: ["projects", workspaceId, filter],
    enabled: enabled && workspaceId !== null,
    // All means both live and archived cards; Archived narrows to the archived ones (P5 review F1).
    queryFn: async () => (await api.listProjects({ archived: filter === "archived" ? "archived" : "all", with_counts: true })).items,
  });
}

/** One board with its columns; project and column writes invalidate this key. */
export function useBoard(projectId: string | undefined, enabled = true) {
  const api = useProjectApi();
  const { workspaceId } = useSessionState();
  return useQuery<Board>({
    queryKey: ["project", workspaceId, projectId],
    enabled: enabled && workspaceId !== null && Boolean(projectId),
    queryFn: () => api.getProject(projectId!),
  });
}

/** The page size of one board column; Load more follows the server's opaque cursor. */
export const boardPage = 100;

/** One column's cards, a page at a time, ordered by the server's card position. */
export function useColumnCards(projectId: string | undefined, column: Column | undefined) {
  const api = useTaskApiForBoard();
  const { workspaceId } = useSessionState();
  return useInfiniteQuery<TaskPage, Error, InfiniteData<TaskPage>, readonly unknown[], string>({
    queryKey: ["project-cards", workspaceId, projectId, column?.id],
    enabled: workspaceId !== null && Boolean(projectId) && column !== undefined,
    initialPageParam: "",
    queryFn: ({ pageParam }) =>
      api.listTasks({
        project_id: projectId,
        project_column_id: column!.id,
        limit: boardPage,
        cursor: pageParam || undefined,
      }),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
}

export const projectKey = (workspaceId: string | null, projectId: string | undefined) =>
  ["project", workspaceId, projectId] as const;
export const cardsKey = (workspaceId: string | null, projectId: string | undefined, columnId?: string) =>
  ["project-cards", workspaceId, projectId, columnId] as const;

/** A card moved, was created or left: refresh every column, the board counts and the list counts. */
export function invalidateBoard(queryClient: QueryClient) {
  void queryClient.invalidateQueries({ queryKey: ["project-cards"] });
  void queryClient.invalidateQueries({ queryKey: ["project"] });
  void queryClient.invalidateQueries({ queryKey: ["projects"] });
  // The Tasks list shows the same cards; its project row may have changed.
  void queryClient.invalidateQueries({ queryKey: ["my-tasks"] });
}
