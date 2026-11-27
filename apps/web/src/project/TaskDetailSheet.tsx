import type { Task, TaskFile, TaskPriority, TaskStatus, UpdateTaskInput } from "@samnak/core";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ExternalLink } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { NativeSelect } from "@/components/ui/native-select";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { useNameOf } from "../chat/names";
import { FormError } from "../components/FormError";
import { useT } from "../i18n/useT";
import { errorKey } from "../lib/errors";
import { useChat } from "../state/chat";
import { useModuleEnabled } from "../modules";
import { useMe, useWorkspaces } from "../state/queries";
import { taskStatusTones } from "../task/format";
import { useBoard, useProjects, useTaskApiForBoard } from "./api";
import { TaskFiles } from "./TaskFiles";

const statuses: TaskStatus[] = ["todo", "doing", "done"];
const priorities: TaskPriority[] = ["low", "normal", "high"];

/**
 * The task sheet behind a board card (P-4, TASK-05): the existing task API, the project row and
 * the card's comments. Files stay one plain line because tasks have no attachments yet.
 */
export function TaskDetailSheet({ taskId, onClose, locked = false }: { taskId: string | null; onClose: () => void; locked?: boolean }) {
  const t = useT();
  const api = useTaskApiForBoard();
  const query = useQuery<Task>({
    queryKey: ["task", taskId],
    enabled: taskId !== null,
    queryFn: () => api.getTask(taskId!),
  });
  const task = query.data;

  return (
    <Sheet open={taskId !== null} onOpenChange={(open) => !open && onClose()}>
      <SheetContent className="w-full overflow-y-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>{t("project.taskDetail.title")}</SheetTitle>
          <SheetDescription className="sr-only">{task?.title ?? ""}</SheetDescription>
        </SheetHeader>

        {query.isPending && (
          <p role="status" className="m-0 px-4 text-sm text-muted-foreground">
            {t("loading")}
          </p>
        )}
        {query.isError && (
          <div role="alert" className="grid gap-2 px-4 text-sm text-destructive">
            <p className="m-0">{t("project.taskDetail.loadError")}</p>
            <Button type="button" variant="outline" size="sm" onClick={() => void query.refetch()}>
              {t("retry")}
            </Button>
          </div>
        )}
        {/* Keyed by task: another card starts from its own values, with no effect syncing state. */}
        {task && <TaskEditor key={task.id} task={task} onClose={onClose} locked={locked} />}
      </SheetContent>
    </Sheet>
  );
}

function TaskEditor({ task, onClose, locked }: { task: Task; onClose: () => void; locked: boolean }) {
  const t = useT();
  const api = useTaskApiForBoard();
  const queryClient = useQueryClient();
  const nameOf = useNameOf();
  const chat = useChat();
  const me = useMe().data?.id;
  const { current } = useWorkspaces();
  const projectOn = useModuleEnabled("project");
  const [title, setTitle] = useState(task.title);
  const [description, setDescription] = useState(task.description);
  const [assigneeId, setAssigneeId] = useState(task.assignee_id ?? "");
  const [due, setDue] = useState(task.due_at ? task.due_at.slice(0, 10) : "");
  const [priority, setPriority] = useState<TaskPriority>(task.priority);
  const [status, setStatus] = useState<TaskStatus>(task.status);
  const [projectId, setProjectId] = useState(task.project_id ?? "");
  const [columnId, setColumnId] = useState(task.project_column_id ?? "");
  const [columnTouched, setColumnTouched] = useState(false);
  const [failed, setFailed] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [files, setFiles] = useState<TaskFile[]>(task.attachments ?? []);
  const [uploadsBlocked, setUploadsBlocked] = useState(false);

  const members = useQuery({
    queryKey: ["chat-channel-members", task.channel_id],
    enabled: chat !== null,
    staleTime: 30_000,
    queryFn: async () => (await chat!.api.listChannelMembers(task.channel_id)).items,
  });

  const canEdit = !locked && (task.creator_id === me || task.assignee_id === me || current?.role === "owner" || current?.role === "admin");
  // Linking an existing task (P-6) picks a project and one of its columns; the first column is
  // the default until the reader chooses another. No project clears both fields.
  const projects = useProjects("all", projectOn);
  const linkedBoard = useBoard(projectId || undefined, projectOn);
  const columns = linkedBoard.data?.columns ?? [];
  const effectiveColumn = columnId || columns[0]?.id || "";
  const columnReady = projectId === "" || columns.length > 0;

  async function save() {
    setSaving(true);
    setFailed(null);
    const projectChanged = projectId !== (task.project_id ?? "");
    // A status change alone must not carry the column: the server moves the card to the first
    // column bound to that status, and a status+column that disagree in one PATCH is a 400 (B2).
    const sendLink = projectOn && (projectChanged || columnTouched);
    const patch: UpdateTaskInput = {
      title: title.trim(),
      description,
      assignee_id: assigneeId || null,
      due_at: due ? new Date(`${due}T00:00:00Z`).toISOString() : null,
      priority,
      attachment_ids: files.map((file) => file.id),
    };
    if (status !== task.status) patch.status = status;
    if (sendLink) {
      patch.project_id = projectId || null;
      patch.project_column_id = projectId ? effectiveColumn || null : null;
    }
    try {
      await api.updateTask(task.id, patch);
      toast.success(t("project.taskDetail.saved"));
      void queryClient.invalidateQueries({ queryKey: ["project-cards"] });
      void queryClient.invalidateQueries({ queryKey: ["my-tasks"] });
      void queryClient.invalidateQueries({ queryKey: ["task", task.id] });
      void queryClient.invalidateQueries({ queryKey: ["projects"] });
      void queryClient.invalidateQueries({ queryKey: ["project"] });
      onClose();
    } catch (err) {
      setFailed(t(errorKey(err)));
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="grid gap-4 px-4 pb-6">
      {!canEdit && <p className="m-0 rounded-md bg-muted/50 p-3 text-sm text-muted-foreground">{t("project.taskDetail.readOnly")}</p>}
      <label className="grid gap-1 text-sm">
        <span>{t("project.task.title")}</span>
        <Input value={title} maxLength={200} readOnly={!canEdit} onChange={(e) => setTitle(e.target.value)} />
      </label>
      <div className="flex flex-wrap items-center gap-2">
        <Badge variant={taskStatusTones[status].badge} className={taskStatusTones[status].text}>
          {t(`task.status.${status}`)}
        </Badge>
        <label className="flex items-center gap-2 text-sm">
          <span className="text-muted-foreground">{t("project.taskDetail.status")}</span>
          <NativeSelect size="sm" value={status} disabled={!canEdit} onChange={(e) => setStatus(e.target.value as TaskStatus)}>
            {statuses.map((s) => (
              <option key={s} value={s}>
                {t(`task.status.${s}`)}
              </option>
            ))}
          </NativeSelect>
        </label>
      </div>
      <label className="grid gap-1 text-sm">
        <span>{t("project.task.description")}</span>
        <textarea
          rows={4}
          maxLength={4000}
          readOnly={!canEdit}
          value={description}
          onChange={(e) => setDescription(e.target.value)}
          className="min-h-24 w-full rounded-md border border-input bg-transparent px-3 py-2 text-sm outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 read-only:bg-muted/30"
        />
      </label>
      <div className="grid gap-3 sm:grid-cols-2">
        <label className="grid gap-1 text-sm">
          <span>{t("project.task.assignee")}</span>
          <NativeSelect value={assigneeId} disabled={!canEdit} onChange={(e) => setAssigneeId(e.target.value)}>
            <option value="">{t("project.task.unassigned")}</option>
            {(members.data ?? []).map((m) => (
              <option key={m.user_id} value={m.user_id}>
                {m.display_name || nameOf(m.user_id)}
              </option>
            ))}
          </NativeSelect>
        </label>
        <label className="grid gap-1 text-sm">
          <span>{t("project.task.due")}</span>
          <Input type="date" value={due} readOnly={!canEdit} onChange={(e) => setDue(e.target.value)} />
        </label>
        <label className="grid gap-1 text-sm">
          <span>{t("project.task.priority")}</span>
          <NativeSelect value={priority} disabled={!canEdit} onChange={(e) => setPriority(e.target.value as TaskPriority)}>
            {priorities.map((p) => (
              <option key={p} value={p}>
                {t(`task.priority.${p}`)}
              </option>
            ))}
          </NativeSelect>
        </label>
      </div>
      {projectOn && (
        <div className="grid gap-3 sm:grid-cols-2">
          <label className="grid gap-1 text-sm">
            <span>{t("project.task.project")}</span>
            <NativeSelect
              value={projectId}
              disabled={!canEdit}
              onChange={(e) => {
                setProjectId(e.target.value);
                setColumnId("");
                setColumnTouched(true);
              }}
            >
              <option value="">{t("project.task.noProject")}</option>
              {(projects.data ?? []).map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </NativeSelect>
          </label>
          {projectId !== "" && (
            <label className="grid gap-1 text-sm">
              <span>{t("project.task.column")}</span>
              <NativeSelect
                value={effectiveColumn}
                disabled={!canEdit || !columnReady}
                onChange={(e) => {
                  const next = e.target.value;
                  setColumnId(next);
                  setColumnTouched(true);
                  // A bound column decides the status at once, so the sheet shows what will be saved.
                  const bound = columns.find((c) => c.id === next)?.status_key;
                  if (bound && (bound === "todo" || bound === "doing" || bound === "done")) setStatus(bound);
                }}
              >
                {columns.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </NativeSelect>
              {!columnReady && <span className="text-xs text-muted-foreground">{t("loading")}</span>}
            </label>
          )}
        </div>
      )}
      {projectOn && projectId !== "" && (
        <Button asChild variant="link" className="h-auto w-fit justify-start px-0">
          <Link to={`/projects/${projectId}`}>{t("project.open")}</Link>
        </Button>
      )}
      <TaskFiles
        saved={task.attachments ?? []}
        onChange={setFiles}
        onBlockedChange={setUploadsBlocked}
        onRemoveSaved={(next) => {
          void api.updateTask(task.id, { attachment_ids: next.map((file) => file.id) }).then(
            () => {
              void queryClient.invalidateQueries({ queryKey: ["task", task.id] });
            },
            (err: unknown) => setFailed(t(errorKey(err))),
          );
        }}
        readOnly={!canEdit}
      />
      {canEdit && uploadsBlocked && <p className="m-0 text-xs text-muted-foreground">{t("project.task.filesSaveBlocked")}</p>}
      <div className="flex flex-wrap gap-2">
        {canEdit && (
          <Button type="button" disabled={saving || !columnReady || uploadsBlocked} onClick={() => void save()}>
            {t("project.taskDetail.save")}
          </Button>
        )}
        {task.message_id ? (
          <Button asChild variant="outline">
            <Link to={`/chat/${task.channel_id}?thread=${task.message_id}`}>
              {t("project.taskDetail.comments")}
              <ExternalLink aria-hidden="true" />
            </Link>
          </Button>
        ) : (
          <Button type="button" variant="outline" disabled>
            {t("project.taskDetail.comments")}
          </Button>
        )}
      </div>
      <FormError message={failed} />
    </div>
  );
}
