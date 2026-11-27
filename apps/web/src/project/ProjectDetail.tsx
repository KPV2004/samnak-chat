import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Archive, ArchiveRestore, ArrowLeft, CalendarDays, Plus, UserRound } from "lucide-react";
import { useState } from "react";
import { Link, useParams, useSearchParams } from "react-router";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { NativeSelect } from "@/components/ui/native-select";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useNameOf } from "../chat/names";
import { Page } from "../components/Page";
import { useCurrentLocale, useT } from "../i18n/useT";
import { errorKey } from "../lib/errors";
import { formatDateTime } from "../lib/format";
import { useModuleEnabled } from "../modules";
import { useMe, useWorkspaces } from "../state/queries";
import { ArchiveProjectDialog } from "./ArchiveProjectDialog";
import { ProjectBoard } from "./Board";
import { NewTaskDialog } from "./NewTaskDialog";
import { ProjectTickets } from "./ProjectTickets";
import { useBoard, useProjectApi } from "./api";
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

const asStatus = (value: string): StatusKey => (statuses.find((s) => s === value) ?? "active") as StatusKey;

type Tab = "overview" | "board" | "tickets";

/** One project: the overview, the Trello-like board and its linked tickets (P5). */
export function ProjectDetail() {
  const { projectId } = useParams();
  const t = useT();
  const locale = useCurrentLocale();
  const nameOf = useNameOf();
  const me = useMe().data;
  const { current } = useWorkspaces();
  const api = useProjectApi();
  const queryClient = useQueryClient();
  const helpdeskOn = useModuleEnabled("helpdesk");
  const [search, setSearch] = useSearchParams();
  const rawTab = search.get("tab");
  const tab: Tab = rawTab === "board" ? "board" : rawTab === "tickets" && helpdeskOn ? "tickets" : "overview";
  const [newTask, setNewTask] = useState<{ columnId?: string } | null>(null);
  const [archiving, setArchiving] = useState(false);

  const board = useBoard(projectId);
  const project = board.data?.project;
  const archived = project?.archived_at != null;
  const canEdit = project !== undefined && (project.created_by === me?.id || current?.role === "owner" || current?.role === "admin");
  const canManage = canEdit && !archived;
  const canRestore = canEdit && archived;

  const changeStatus = useMutation({
    mutationFn: (status: StatusKey) => api.updateProject(project!.id, { status }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["project"] }),
  });

  const restore = useMutation({
    mutationFn: () => api.restoreProject(project!.id),
    onSuccess: () => {
      toast.success(t("project.restored"));
      return Promise.all([
        queryClient.invalidateQueries({ queryKey: ["project"] }),
        queryClient.invalidateQueries({ queryKey: ["projects"] }),
      ]);
    },
  });

  function setTab(next: Tab) {
    const params = new URLSearchParams(search);
    if (next === "overview") params.delete("tab");
    else params.set("tab", next);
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
  const status = asStatus(project.status);

  return (
    <Page
      title={
        <span className="flex min-w-0 items-center gap-2">
          <Button asChild variant="ghost" size="icon-sm" className="-ml-2 md:hidden">
            <Link to={archived ? "/projects?filter=archived" : "/projects"} aria-label={t("project.back")}>
              <ArrowLeft aria-hidden="true" />
            </Link>
          </Button>
          <span className="truncate">{project.name}</span>
        </span>
      }
      width="wide"
      actions={
        archived
          ? canRestore ? (
              <Button type="button" variant="outline" disabled={restore.isPending} onClick={() => restore.mutate()}>
                <ArchiveRestore aria-hidden="true" />
                {t("project.restore")}
              </Button>
            ) : undefined
          : (
            <div className="flex flex-wrap gap-2">
              {canEdit && (
                <Button type="button" variant="outline" onClick={() => setArchiving(true)}>
                  <Archive aria-hidden="true" />
                  {t("project.archive")}
                </Button>
              )}
              <Button type="button" onClick={() => setNewTask({})}>
                <Plus aria-hidden="true" />
                {t("project.newTask")}
              </Button>
            </div>
          )
      }
    >
      {archived && (
        <p role="status" className="m-0 rounded-md border bg-muted/50 p-3 text-sm">
          {t("project.archivedBanner")}
        </p>
      )}
      <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
        <Badge variant="outline" className={statusTones[status]}>
          {t(statusKey[status])}
        </Badge>
        {archived && <Badge variant="secondary">{t("project.archived")}</Badge>}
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
        <span>{t("project.counts", { tasks: project.task_count, tickets: project.ticket_count })}</span>
      </div>

      <Tabs value={tab} onValueChange={(value) => setTab(value as Tab)}>
        <TabsList className="w-full max-w-md justify-start overflow-x-auto">
          <TabsTrigger value="overview">{t("project.overview")}</TabsTrigger>
          <TabsTrigger value="board">{t("project.tab.board")}</TabsTrigger>
          {helpdeskOn && <TabsTrigger value="tickets">{t("project.tab.tickets")}</TabsTrigger>}
        </TabsList>
      </Tabs>

      {tab === "overview" && (
        <div className="grid max-w-3xl gap-4">
          {project.description && <p className="m-0 whitespace-pre-wrap text-sm">{project.description}</p>}
          {canEdit && !archived ? (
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
      )}

      {tab === "board" && (
        <ProjectBoard
          board={board.data!}
          canManage={canManage}
          onOpenTask={openTask}
          onNewTask={(columnId) => setNewTask({ columnId })}
        />
      )}

      {tab === "tickets" && helpdeskOn && <ProjectTickets projectId={project.id} />}

      {newTask && (
        <NewTaskDialog
          projectId={project.id}
          projectName={project.name}
          columnId={newTask.columnId ?? board.data?.columns[0]?.id}
          open
          onOpenChange={(open) => !open && setNewTask(null)}
          onCreated={() => {
            void board.refetch();
            void queryClient.invalidateQueries({ queryKey: ["project-cards"] });
            void queryClient.invalidateQueries({ queryKey: ["projects"] });
          }}
        />
      )}

      <TaskDetailSheet taskId={search.get("task")} onClose={closeTask} locked={archived} />

      <ArchiveProjectDialog project={project} open={archiving} onOpenChange={setArchiving} />
    </Page>
  );
}
