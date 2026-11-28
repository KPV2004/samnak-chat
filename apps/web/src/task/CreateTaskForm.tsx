import type { Message, TaskFile, TaskPriority } from "@samnak/core";
import { useQuery } from "@tanstack/react-query";
import { toast } from "sonner";
import { useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { FormError } from "../components/FormError";
import { MoreOptions } from "../components/MoreOptions";
import { NativeSelect } from "@/components/ui/native-select";
import { Textarea } from "@/components/ui/textarea";
import { toReadable } from "../chat/mentions";
import { useNameOf } from "../chat/names";
import { Field } from "../components/Field";
import { useT } from "../i18n/useT";
import type { MessageKey } from "../i18n/messages";
import { errorKey } from "../lib/errors";
import { useChat } from "../state/chat";
import { useTaskApi } from "./api";
import { TaskFiles } from "../project/TaskFiles";

const maxTitle = 200;
const priorities: TaskPriority[] = ["low", "normal", "high"];

interface Props {
  /** The message the task is made from: its text is the default title and its ID is the source. */
  message: Message;
  channelId: string;
  onDone(): void;
}

/**
 * The "Create task" form of a message (TASK-01), in a dialog that opens when the chat
 * mounts it. The server posts the `task.item` card in the channel when the task is
 * created, so the dialog only closes.
 */
export function CreateTaskForm({ message, channelId, onDone }: Props) {
  const t = useT();
  const chat = useChat();
  const api = useTaskApi();
  const nameOf = useNameOf();
  // A title is plain text, so mentions show as names here.
  const [title, setTitle] = useState(() => [...toReadable(message.body, nameOf).text.trim()].slice(0, maxTitle).join(""));
  const [assigneeId, setAssigneeId] = useState("");
  const [due, setDue] = useState("");
  const [priority, setPriority] = useState<TaskPriority>("normal");
  const [description, setDescription] = useState("");
  const [titleError, setTitleError] = useState<MessageKey | null>(null);
  const [failed, setFailed] = useState<MessageKey | null>(null);
  const [saving, setSaving] = useState(false);
  const [files, setFiles] = useState<TaskFile[]>([]);
  const [uploadsBlocked, setUploadsBlocked] = useState(false);

  const members = useQuery({
    queryKey: ["chat-channel-members", channelId],
    enabled: chat !== null,
    staleTime: 30_000,
    queryFn: async () => (await chat!.api.listChannelMembers(channelId)).items,
  });

  async function submit(e: FormEvent) {
    e.preventDefault();
    const clean = title.trim();
    if (clean === "" || [...clean].length > maxTitle) {
      setTitleError(clean === "" ? "task.titleRequired" : "task.titleHint");
      return;
    }
    setTitleError(null);
    setFailed(null);
    setSaving(true);
    try {
      await api.createTask({
        channel_id: channelId,
        title: clean,
        source_message_id: message.id,
        priority,
        ...(description.trim() ? { description: description.trim() } : {}),
        ...(assigneeId ? { assignee_id: assigneeId } : {}),
        // The end of the chosen day, in the sender's time zone.
        ...(due ? { due_at: new Date(`${due}T23:59:59`).toISOString() } : {}),
        ...(files.length > 0 ? { attachment_ids: files.map((file) => file.id) } : {}),
      });
      toast.success(t("task.created"));
      onDone();
    } catch (err) {
      setFailed(errorKey(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onDone()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("task.createTitle")}</DialogTitle>
          <DialogDescription>{t("task.createHint")}</DialogDescription>
        </DialogHeader>
        <form aria-label={t("task.createTitle")} onSubmit={(e) => void submit(e)} noValidate>
          <Field
            label={t("task.title")}
            hint={t("task.titleHint")}
            error={titleError ? t(titleError) : undefined}
            value={title}
            maxLength={maxTitle}
            onChange={(e) => setTitle(e.target.value)}
          />
          <Field label={t("task.assignee")}>
            {({ id, describedBy }) => (
              <NativeSelect id={id} aria-describedby={describedBy} containerClassName="w-full" value={assigneeId} onChange={(e) => setAssigneeId(e.target.value)}>
                <option value="">{t("task.unassigned")}</option>
                {(members.data ?? []).map((m) => (
                  <option key={m.user_id} value={m.user_id}>
                    {m.display_name || nameOf(m.user_id)}
                  </option>
                ))}
              </NativeSelect>
            )}
          </Field>
          <Field label={t("task.due")} type="date" value={due} onChange={(e) => setDue(e.target.value)} />
          <Field label={t("task.priority")}>
            {({ id, describedBy }) => (
              <NativeSelect
                id={id}
                aria-describedby={describedBy}
                containerClassName="w-full"
                value={priority}
                onChange={(e) => setPriority(e.target.value as TaskPriority)}
              >
                {priorities.map((p) => (
                  <option key={p} value={p}>
                    {t(`task.priority.${p}`)}
                  </option>
                ))}
              </NativeSelect>
            )}
          </Field>
          <MoreOptions>
            <Field label={t("task.description")}>
              {({ id, describedBy }) => (
                <Textarea
                  id={id}
                  aria-describedby={describedBy}
                  rows={3}
                  maxLength={4000}
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                />
              )}
            </Field>
            <TaskFiles saved={[]} onChange={setFiles} onBlockedChange={setUploadsBlocked} />
          </MoreOptions>
          {uploadsBlocked && <p className="m-0 text-xs text-muted-foreground">{t("project.task.filesSaveBlocked")}</p>}
          <FormError message={failed ? t(failed) : null} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onDone}>
              {t("cancel")}
            </Button>
            <Button type="submit" disabled={saving || uploadsBlocked}>
              {t("task.create")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
