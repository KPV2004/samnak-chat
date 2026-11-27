import { createProjectApi, createTaskApi, type Board, type Project, type TaskPage } from "@samnak/core";
import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { useSession } from "../state/session";
import { useSessionState } from "../state/session";

/** The project and task calls, on the session's authenticated client. */
export function useProjectApi() {
  const session = useSession();
  return useMemo(() => createProjectApi(session.client), [session]);
}

export function useTaskApiForBoard() {
  const session = useSession();
  return useMemo(() => createTaskApi(session.client), [session]);
}

export function useProjects(enabled = true) {
  const api = useProjectApi();
  const { workspaceId } = useSessionState();
  return useQuery<Project[]>({
    queryKey: ["projects", workspaceId],
    enabled: enabled && workspaceId !== null,
    queryFn: async () => (await api.listProjects()).items,
  });
}

/** One board with its columns; the project and column writes invalidate this key. */
export function useBoard(projectId: string | undefined, enabled = true) {
  const api = useProjectApi();
  const { workspaceId } = useSessionState();
  return useQuery<Board>({
    queryKey: ["project", workspaceId, projectId],
    enabled: enabled && workspaceId !== null && Boolean(projectId),
    queryFn: () => api.getProject(projectId!),
  });
}

/** Every card of a board. The API has no cursor by position yet, so one page of 100 is the board. */
export const boardPage = 100;

export function useBoardTasks(projectId: string | undefined, enabled = true) {
  const api = useTaskApiForBoard();
  const { workspaceId } = useSessionState();
  return useQuery<TaskPage>({
    queryKey: ["project-cards", workspaceId, projectId],
    enabled: enabled && workspaceId !== null && Boolean(projectId),
    queryFn: () => api.listTasks({ project_id: projectId, limit: boardPage }),
  });
}

export const projectKey = (workspaceId: string | null, projectId: string | undefined) =>
  ["project", workspaceId, projectId] as const;
export const cardsKey = (workspaceId: string | null, projectId: string | undefined) =>
  ["project-cards", workspaceId, projectId] as const;
