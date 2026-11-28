import type { Channel, TaskFile, TaskPriority } from "@samnak/core";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { NativeSelect } from "@/components/ui/native-select";
import { MoreOptions } from "../components/MoreOptions";
import { FormError } from "../components/FormError";
import { Field } from "../components/Field";
import { useT } from "../i18n/useT";
import { errorKey } from "../lib/errors";
import { channelTitle, useNameOf } from "../chat/names";
import { useChat, useChatState } from "../state/chat";
import { useTaskApiForBoard } from "./api";
import { TaskFiles } from "./TaskFiles";

const maxTitle = 200;
const priorities: TaskPriority[] = ["low", "normal", "high"];

/** Opens a new task straight onto a board column; the channel is required by the task API. */
export function NewTaskDialog({
  projectId,
  projectName,
  columnId,
  open,
  onOpenChange,
  onCreated,
}: {
  projectId: string;
  projectName: string;
  columnId: string | undefined;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated: () => void;
}) {
  const t = useT();
  const api = useTaskApiForBoard();
  const queryClient = useQueryClient();
  const chat = useChat();
  const nameOf = useNameOf();
  const { channels } = useChatState();
  const joined: Channel[] = Object.values(channels)
    .map((s) => s.channel)
    .filter((c) => !c.archived_at);
  const [title, setTitle] = useState("");
  const [channelId, setChannelId] = useState(joined[0]?.id ?? "");
  const [assigneeId, setAssigneeId] = useState("");
  const [due, setDue] = useState("");
  const [priority, setPriority] = useState<TaskPriority>("normal");
  const [description, setDescription] = useState("");
  const [errors, setErrors] = useState<{ title?: string; channel?: string }>({});
  const [failed, setFailed] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [files, setFiles] = useState<TaskFile[]>([]);
  const [uploadsBlocked, setUploadsBlocked] = useState(false);

  const members = useQuery({
    queryKey: ["chat-channel-members", channelId],
    enabled: chat !== null && channelId !== "",
    staleTime: 30_000,
    queryFn: async () => (await chat!.api.listChannelMembers(channelId)).items,
  });

  function close() {
    onOpenChange(false);
    setTitle("");
    setDue("");
    setPriority("normal");
    setDescription("");
    setAssigneeId("");
    setErrors({});
    setFailed(null);
    setFiles([]);
    setUploadsBlocked(false);
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    const clean = title.trim();
    const next: typeof errors = {};
    if (clean === "") next.title = t("project.task.titleRequired");
    if (channelId === "") next.channel = t("project.task.channelRequired");
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    setSaving(true);
    setFailed(null);
    try {
      await api.createTask({
        title: clean,
        channel_id: channelId,
        project_id: projectId,
        ...(columnId ? { project_column_id: columnId } : {}),
        ...(assigneeId ? { assignee_id: assigneeId } : {}),
        ...(due ? { due_at: new Date(`${due}T00:00:00Z`).toISOString() } : {}),
        ...(description.trim() ? { description: description.trim() } : {}),
        ...(files.length > 0 ? { attachment_ids: files.map((file) => file.id) } : {}),
        priority,
      });
      toast.success(t("project.task.created"));
      close();
      onCreated();
      return queryClient.invalidateQueries({ queryKey: ["project-cards"] });
    } catch (err) {
      setFailed(t(errorKey(err)));
    } finally {
      setSaving(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={(next) => (next ? onOpenChange(true) : close())}>
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t("project.newTask.title", { project: projectName })}</DialogTitle>
          <DialogDescription>{t("project.newTask.hint")}</DialogDescription>
        </DialogHeader>
        {joined.length === 0 ? (
          <p className="m-0 text-sm text-muted-foreground">{t("project.task.noChannels")}</p>
        ) : (
          <form onSubmit={submit} noValidate className="grid gap-4">
            <Field label={t("project.task.title")} error={errors.title}>
              {({ id, describedBy, invalid }) => (
                <Input
                  id={id}
                  autoFocus
                  value={title}
                  maxLength={maxTitle}
                  aria-invalid={invalid || undefined}
                  aria-describedby={describedBy}
                  onChange={(e) => setTitle(e.target.value)}
                />
              )}
            </Field>
            <Field label={t("project.task.channel")} error={errors.channel}>
              {({ id }) => (
                <NativeSelect id={id} value={channelId} onChange={(e) => setChannelId(e.target.value)}>
                  {joined.map((c) => (
                    <option key={c.id} value={c.id}>
                      {channelTitle(c, chat?.userId ?? "", nameOf, t)}
                    </option>
                  ))}
                </NativeSelect>
              )}
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <label className="grid gap-1 text-sm">
                <span>{t("project.task.assignee")}</span>
                <NativeSelect value={assigneeId} onChange={(e) => setAssigneeId(e.target.value)}>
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
                <Input type="date" value={due} onChange={(e) => setDue(e.target.value)} />
              </label>
            </div>
            <label className="grid gap-1 text-sm">
              <span>{t("project.task.priority")}</span>
              <NativeSelect value={priority} onChange={(e) => setPriority(e.target.value as TaskPriority)}>
                {priorities.map((p) => (
                  <option key={p} value={p}>
                    {t(`task.priority.${p}`)}
                  </option>
                ))}
              </NativeSelect>
            </label>
            <MoreOptions>
              <Field label={t("project.task.description")}>
                {({ id }) => (
                  <textarea
                    id={id}
                    rows={3}
                    maxLength={4000}
                    value={description}
                    onChange={(e) => setDescription(e.target.value)}
                    className="min-h-20 w-full rounded-md border border-input bg-transparent px-3 py-2 text-sm outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
                  />
                )}
              </Field>
              <TaskFiles saved={[]} onChange={setFiles} onBlockedChange={setUploadsBlocked} />
            </MoreOptions>
            {uploadsBlocked && <p className="m-0 text-xs text-muted-foreground">{t("project.task.filesSaveBlocked")}</p>}
            <FormError message={failed} />
            <DialogFooter>
              <Button type="button" variant="outline" onClick={close}>
                {t("cancel")}
              </Button>
              <Button type="submit" disabled={saving || uploadsBlocked}>
                {t("project.task.create")}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
