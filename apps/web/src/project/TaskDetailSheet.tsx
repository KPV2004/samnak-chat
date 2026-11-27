import type { Task, TaskPriority, TaskStatus } from "@samnak/core";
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
import { useMe, useWorkspaces } from "../state/queries";
import { taskStatusTones } from "../task/format";
import { useTaskApiForBoard } from "./api";

const statuses: TaskStatus[] = ["todo", "doing", "done"];
const priorities: TaskPriority[] = ["low", "normal", "high"];

/**
 * The task sheet behind a board card (P-4, TASK-05): the existing task API, the project row and
 * the card's comments. Files stay one plain line because tasks have no attachments yet.
 */
export function TaskDetailSheet({ taskId, onClose }: { taskId: string | null; onClose: () => void }) {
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
        {task && <TaskEditor key={task.id} task={task} onClose={onClose} />}
      </SheetContent>
    </Sheet>
  );
}

function TaskEditor({ task, onClose }: { task: Task; onClose: () => void }) {
  const t = useT();
  const api = useTaskApiForBoard();
  const queryClient = useQueryClient();
  const nameOf = useNameOf();
  const chat = useChat();
  const me = useMe().data?.id;
  const { current } = useWorkspaces();
  const [title, setTitle] = useState(task.title);
  const [description, setDescription] = useState(task.description);
  const [assigneeId, setAssigneeId] = useState(task.assignee_id ?? "");
  const [due, setDue] = useState(task.due_at ? task.due_at.slice(0, 10) : "");
  const [priority, setPriority] = useState<TaskPriority>(task.priority);
  const [status, setStatus] = useState<TaskStatus>(task.status);
  const [failed, setFailed] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const members = useQuery({
    queryKey: ["chat-channel-members", task.channel_id],
    enabled: chat !== null,
    staleTime: 30_000,
    queryFn: async () => (await chat!.api.listChannelMembers(task.channel_id)).items,
  });

  const canEdit = task.creator_id === me || task.assignee_id === me || current?.role === "owner" || current?.role === "admin";

  async function save() {
    setSaving(true);
    setFailed(null);
    try {
      await api.updateTask(task.id, {
        title: title.trim(),
        description,
        assignee_id: assigneeId || null,
        due_at: due ? new Date(`${due}T00:00:00Z`).toISOString() : null,
        priority,
        status,
      });
      toast.success(t("project.taskDetail.saved"));
      void queryClient.invalidateQueries({ queryKey: ["project-cards"] });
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
        {task.project_id && (
          <div className="grid gap-1 text-sm">
            <span>{t("project.title")}</span>
            <Button asChild variant="link" className="h-auto justify-start px-0">
              <Link to={`/projects/${task.project_id}`}>{t("project.open")}</Link>
            </Button>
          </div>
        )}
      </div>
      <p className="m-0 text-xs text-muted-foreground">{t("project.taskDetail.files")}</p>
      <div className="flex flex-wrap gap-2">
        <Button type="button" disabled={!canEdit || saving} onClick={() => void save()}>
          {t("project.taskDetail.save")}
        </Button>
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
