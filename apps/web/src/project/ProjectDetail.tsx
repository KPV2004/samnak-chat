import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, CalendarDays, Plus, UserRound } from "lucide-react";
import { useState } from "react";
import { Link, useParams, useSearchParams } from "react-router";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { NativeSelect } from "@/components/ui/native-select";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useNameOf } from "../chat/names";
import { Page } from "../components/Page";
import { useCurrentLocale, useT } from "../i18n/useT";
import { errorKey } from "../lib/errors";
import { formatDateTime } from "../lib/format";
import { useMe, useWorkspaces } from "../state/queries";
import { ProjectBoard } from "./Board";
import { NewTaskDialog } from "./NewTaskDialog";
import { useBoard, useBoardTasks, useProjectApi } from "./api";
import { TaskDetailSheet } from "./TaskDetailSheet";

type StatusKey = "active" | "in_progress" | "completed";
const statuses = ["active", "in_progress", "completed"] as const;
const statusKey: Record<StatusKey, "project.status.active" | "project.status.in_progress" | "project.status.completed"> = {
  active: "project.status.active",
  in_progress: "project.status.in_progress",
  completed: "project.status.completed",
};
const statusTones = {
  active: "border-success/40 text-success",
  in_progress: "border-warning/50 text-warning",
  completed: "border-border text-muted-foreground",
} as const;

type Tab = "overview" | "board";

/** One project: the overview and the Trello-like board of its tasks. */
export function ProjectDetail() {
  const { projectId } = useParams();
  const t = useT();
  const locale = useCurrentLocale();
  const nameOf = useNameOf();
  const me = useMe().data;
  const { current } = useWorkspaces();
  const api = useProjectApi();
  const queryClient = useQueryClient();
  const [search, setSearch] = useSearchParams();
  const tab: Tab = search.get("tab") === "board" ? "board" : "overview";
  const [newTask, setNewTask] = useState<{ columnId?: string } | null>(null);

  const board = useBoard(projectId);
  const cards = useBoardTasks(projectId, tab === "board");
  const project = board.data?.project;
  const canManage =
    project !== undefined &&
    (project.created_by === me?.id || current?.role === "owner" || current?.role === "admin");

  const changeStatus = useMutation({
    mutationFn: (status: StatusKey) => api.updateProject(project!.id, { status }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["project"] }),
  });

  function setTab(next: Tab) {
    const params = new URLSearchParams(search);
    if (next === "board") params.set("tab", "board");
    else params.delete("tab");
    setSearch(params, { replace: true });
  }

  function openTask(taskId: string) {
    const params = new URLSearchParams(search);
    params.set("task", taskId);
    setSearch(params);
  }

  function closeTask() {
    const params = new URLSearchParams(search);
    params.delete("task");
    setSearch(params);
  }

  if (board.isPending) {
    return (
      <Page title={t("rail.projects")} width="wide">
        <p role="status" className="m-0 text-sm text-muted-foreground">
          {t("loading")}
        </p>
      </Page>
    );
  }
  if (board.isError) {
    return (
      <Page title={t("rail.projects")} width="wide">
        <div role="alert" className="flex flex-wrap items-center gap-2 text-sm text-destructive">
          <p className="m-0">{t(errorKey(board.error, { 404: "project.notFound" }))}</p>
          <Button type="button" variant="outline" size="sm" onClick={() => void board.refetch()}>
            {t("retry")}
          </Button>
        </div>
      </Page>
    );
  }
  if (!project) return null;

  const due = project.due_at ? formatDateTime(project.due_at, locale) : null;

  return (
    <Page
      title={
        <span className="flex min-w-0 items-center gap-2">
          <Button asChild variant="ghost" size="icon-sm" className="-ml-2 md:hidden">
            <Link to="/projects" aria-label={t("project.back")}>
              <ArrowLeft aria-hidden="true" />
            </Link>
          </Button>
          <span className="truncate">{project.name}</span>
        </span>
      }
      width="wide"
      actions={
        <Button type="button" onClick={() => setNewTask({})}>
          <Plus aria-hidden="true" />
          {t("project.newTask")}
        </Button>
      }
    >
      <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
        <Badge variant="outline" className={statusTones[(project.status as StatusKey) in statusTones ? (project.status as StatusKey) : "active"]}>
          {t(statusKey[(project.status as StatusKey) in statusKey ? (project.status as StatusKey) : "active"])}
        </Badge>
        <span className="inline-flex items-center gap-1">
          <UserRound aria-hidden="true" className="size-4" />
          {t("project.creator", { name: nameOf(project.created_by) })}
        </span>
        {due && (
          <span className="inline-flex items-center gap-1">
            <CalendarDays aria-hidden="true" className="size-4" />
            {t("project.dueOn", { date: due })}
          </span>
        )}
      </div>

      <Tabs value={tab} onValueChange={(value) => setTab(value as Tab)}>
        <TabsList className="max-w-md">
          <TabsTrigger value="overview">{t("project.overview")}</TabsTrigger>
          <TabsTrigger value="board">{t("project.tab.board")}</TabsTrigger>
        </TabsList>
      </Tabs>

      {tab === "overview" ? (
        <div className="grid max-w-3xl gap-4">
          {project.description && <p className="m-0 whitespace-pre-wrap text-sm">{project.description}</p>}
          {canManage ? (
            <label className="grid max-w-xs gap-1 text-sm">
              <span className="text-muted-foreground">{t("project.status.label")}</span>
              <NativeSelect value={project.status} disabled={changeStatus.isPending} onChange={(e) => changeStatus.mutate(e.target.value as StatusKey)}>
                {statuses.map((s) => (
                  <option key={s} value={s}>
                    {t(statusKey[s])}
                  </option>
                ))}
              </NativeSelect>
            </label>
          ) : (
            <p className="m-0 text-sm text-muted-foreground">{t("project.roleRequired")}</p>
          )}
        </div>
      ) : (
        <>
          {cards.isError && (
            <div role="alert" className="flex flex-wrap items-center gap-2 text-sm text-destructive">
              <p className="m-0">{t(errorKey(cards.error))}</p>
              <Button type="button" variant="outline" size="sm" onClick={() => void cards.refetch()}>
                {t("retry")}
              </Button>
            </div>
          )}
          {cards.isPending ? (
            <p role="status" className="m-0 text-sm text-muted-foreground">
              {t("loading")}
            </p>
          ) : (
            <ProjectBoard
              board={board.data!}
              tasks={cards.data?.items ?? []}
              canManage={canManage}
              onOpenTask={openTask}
              onNewTask={(columnId) => setNewTask({ columnId })}
            />
          )}
        </>
      )}

      {newTask && (
        <NewTaskDialog
          projectId={project.id}
          projectName={project.name}
          columnId={newTask.columnId ?? board.data?.columns[0]?.id}
          open
          onOpenChange={(open) => !open && setNewTask(null)}
          onCreated={() => void cards.refetch()}
        />
      )}

      <TaskDetailSheet taskId={search.get("task")} onClose={closeTask} />
    </Page>
  );
}
