import type { TaskFile } from "@samnak/core";
import { FileText, Image as ImageIcon, Paperclip, Trash2, Upload, X } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { useT } from "../i18n/useT";
import { errorKey } from "../lib/errors";
import { useTaskApiForBoard } from "./api";

const maxFiles = 10;
const maxBytes = 50 * 1024 * 1024;

interface Row {
  key: string;
  file: File;
  status: "uploading" | "failed";
  progress: number;
  cancel: () => void;
}

function sizeText(size: number): string {
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${Math.round(size / 1024)} KB`;
  return `${(size / (1024 * 1024)).toFixed(1)} MB`;
}

/**
 * The files section of a task (P5, task-create/task-detail): each pick uploads at once through
 * POST /task/uploads and a PUT to storage, with progress, cancel and retry. The saved set is the
 * attachment ids the form sends on create or PATCH.
 */
export function TaskFiles({
  saved,
  onChange,
  onBlockedChange,
  onRemoveSaved,
  readOnly = false,
}: {
  saved: TaskFile[];
  onChange: (files: TaskFile[]) => void;
  /** True while an upload runs or a failed row is waiting for retry, so Save can stay disabled. */
  onBlockedChange?: (blocked: boolean) => void;
  /** Called with the remaining files after a saved file is removed, so the API can detach it at once. */
  onRemoveSaved?: (files: TaskFile[]) => void;
  readOnly?: boolean;
}) {
  const t = useT();
  const api = useTaskApiForBoard();
  const input = useRef<HTMLInputElement>(null);
  const nextKey = useRef(0);
  const [files, setFiles] = useState<TaskFile[]>(saved);
  const filesRef = useRef(files);
  const [rows, setRows] = useState<Row[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [removing, setRemoving] = useState<TaskFile | null>(null);
  const [preview, setPreview] = useState<{ file: TaskFile; url: string } | null>(null);
  const [previewing, setPreviewing] = useState(false);

  function commit(next: TaskFile[]) {
    filesRef.current = next;
    setFiles(next);
    onChange(next);
  }

  function setRow(key: string, patch: Partial<Row>) {
    setRows((current) => current.map((row) => (row.key === key ? { ...row, ...patch } : row)));
  }

  function removeRow(key: string) {
    setRows((current) => current.filter((row) => row.key !== key));
  }

  useEffect(() => {
    onBlockedChange?.(rows.some((r) => r.status === "uploading" || r.status === "failed"));
  }, [rows, onBlockedChange]);

  async function send(file: File, key: string) {
    const ticket = await api.requestUpload({
      file_name: file.name.slice(0, 255),
      size: file.size,
      mime_type: file.type || "application/octet-stream",
    });
    const xhr = new XMLHttpRequest();
    const cancel = () => xhr.abort();
    setRow(key, { cancel });
    xhr.open(ticket.upload.method, ticket.upload.url, true);
    // The browser owns these headers; setting them throws "Refused to set unsafe header".
    const unsafe = new Set(["content-length", "host", "connection", "cookie", "origin", "referer", "user-agent"]);
    for (const [header, value] of Object.entries(ticket.upload.headers)) {
      if (!unsafe.has(header.toLowerCase())) xhr.setRequestHeader(header, value);
    }
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable) setRow(key, { progress: Math.round((event.loaded / event.total) * 100) });
    };
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        removeRow(key);
        const attached: TaskFile = {
          id: ticket.attachment_id,
          file_name: file.name,
          size: file.size,
          mime_type: file.type || "application/octet-stream",
        };
        commit([...filesRef.current, attached]);
      } else {
        setRow(key, { status: "failed" });
      }
    };
    xhr.onerror = () => setRow(key, { status: "failed" });
    xhr.onabort = () => removeRow(key);
    xhr.send(file);
  }

  function pick(picked: FileList | null) {
    setError(null);
    if (!picked || picked.length === 0) return;
    const room = maxFiles - files.length - rows.length;
    if (picked.length > room) {
      setError(t("project.task.filesLimit"));
      return;
    }
    if ([...picked].some((file) => file.size > maxBytes)) {
      setError(t("project.task.filesTooLarge"));
      return;
    }
    for (const file of picked) {
      nextKey.current += 1;
      const key = `${file.name}-${file.size}-${nextKey.current}`;
      setRows((current) => [...current, { key, file, status: "uploading", progress: 0, cancel: () => {} }]);
      void send(file, key).catch(() => setRow(key, { status: "failed" }));
    }

  }

  function retry(row: Row) {
    setRow(row.key, { status: "uploading", progress: 0 });
    void send(row.file, row.key).catch(() => setRow(row.key, { status: "failed" }));
  }

  async function openPreview(file: TaskFile) {
    setPreviewing(true);
    try {
      const { url } = await api.getAttachmentUrl(file.id);
      setPreview({ file, url });
    } catch (err) {
      setError(t(errorKey(err)));
    } finally {
      setPreviewing(false);
    }
  }

  function confirmRemove() {
    if (!removing) return;
    const next = files.filter((file) => file.id !== removing.id);
    commit(next);
    onRemoveSaved?.(next);
    toast.success(t("project.task.filesRemoved"));
    setRemoving(null);
  }

  return (
    <section aria-label={t("project.task.files")} className="grid gap-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-sm font-medium">{t("project.task.files")}</span>
        {!readOnly && (
          <>
            <input
              ref={input}
              type="file"
              multiple
              className="sr-only"
              onChange={(e) => {
                pick(e.target.files);
                e.target.value = "";
              }}
            />
            <Button type="button" variant="outline" size="sm" onClick={() => input.current?.click()}>
              <Paperclip aria-hidden="true" />
              {t("project.task.filesAdd")}
            </Button>
          </>
        )}
      </div>
      <p className="m-0 text-xs text-muted-foreground">{t("project.task.filesHint")}</p>

      {(files.length > 0 || rows.length > 0) && (
        <ul className="m-0 grid list-none gap-2 p-0">
          {files.map((file) => (
            <li key={file.id} className="flex items-center gap-2 rounded-md border bg-card p-2 text-sm">
              {file.mime_type.startsWith("image/") ? (
                <button type="button" className="relative shrink-0" aria-hidden="true" tabIndex={-1} onClick={() => void openPreview(file)}>
                  <AttachmentThumb file={file} />
                </button>
              ) : (
                <FileText aria-hidden="true" className="size-5 shrink-0 text-muted-foreground" />
              )}
              <button
                type="button"
                className="min-w-0 flex-1 truncate text-left outline-none hover:underline focus-visible:underline"
                aria-label={t("project.task.filesPreview", { name: file.file_name })}
                onClick={() => void openPreview(file)}
                disabled={previewing}
              >
                {file.file_name}
              </button>
              <span className="shrink-0 text-xs text-muted-foreground">{sizeText(file.size)}</span>
              {!readOnly && (
                <Button type="button" variant="ghost" size="icon-sm" aria-label={t("project.task.filesRemove", { name: file.file_name })} onClick={() => setRemoving(file)}>
                  <Trash2 aria-hidden="true" />
                </Button>
              )}
            </li>
          ))}
          {rows.map((row) => (
            <li key={row.key} className="grid gap-1 rounded-md border bg-card p-2 text-sm">
              <div className="flex items-center gap-2">
                {row.file.type.startsWith("image/") ? (
                  <ImageIcon aria-hidden="true" className="size-5 shrink-0 text-muted-foreground" />
                ) : (
                  <FileText aria-hidden="true" className="size-5 shrink-0 text-muted-foreground" />
                )}
                <span className="min-w-0 flex-1 truncate">{row.file.name}</span>
                <span className="shrink-0 text-xs text-muted-foreground">{sizeText(row.file.size)}</span>
                {row.status === "uploading" ? (
                  <Button type="button" variant="ghost" size="icon-sm" aria-label={t("project.task.filesCancel")} onClick={() => row.cancel()}>
                    <X aria-hidden="true" />
                  </Button>
                ) : (
                  <Button type="button" variant="outline" size="sm" onClick={() => retry(row)}>
                    {t("project.task.filesRetry")}
                  </Button>
                )}
              </div>
              {row.status === "uploading" ? (
                <div className="grid gap-1">
                  <progress className="h-1.5 w-full" value={row.progress} max={100} aria-label={t("project.task.filesUploading", { name: row.file.name, n: row.progress })} />
                  <span className="text-xs text-muted-foreground" aria-live="polite">
                    {t("project.task.filesUploading", { name: row.file.name, n: row.progress })}
                  </span>
                </div>
              ) : (
                <span role="alert" className="text-xs text-destructive">
                  {t("project.task.filesFailed", { name: row.file.name })}
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
      {files.length === 0 && rows.length === 0 && <p className="m-0 text-xs text-muted-foreground">{t("project.task.filesEmpty")}</p>}
      {error && (
        <p role="alert" className="m-0 text-xs text-destructive">
          {error}
        </p>
      )}

      <Dialog open={removing !== null} onOpenChange={(open) => !open && setRemoving(null)}>
        <DialogContent className="sm:max-w-sm">
          <DialogHeader>
            <DialogTitle>{t("project.task.filesRemoveTitle", { name: removing?.file_name ?? "" })}</DialogTitle>
            <DialogDescription>{t("project.task.filesRemoveBody")}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setRemoving(null)}>
              {t("cancel")}
            </Button>
            <Button type="button" variant="destructive" onClick={confirmRemove}>
              {t("project.task.filesRemove", { name: removing?.file_name ?? "" })}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={preview !== null} onOpenChange={(open) => !open && setPreview(null)}>
        <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>{t("project.task.filesPreview", { name: preview?.file.file_name ?? "" })}</DialogTitle>
          </DialogHeader>
          {preview?.file.mime_type.startsWith("image/") && <img src={preview.url} alt={preview.file.file_name} className="max-h-[70dvh] w-full object-contain" />}
          {preview?.file.mime_type === "application/pdf" && <iframe src={preview.url} title={preview.file.file_name} className="h-[70dvh] w-full" />}
          {preview && !preview.file.mime_type.startsWith("image/") && preview.file.mime_type !== "application/pdf" && (
            <Button asChild variant="outline">
              <a href={preview.url} download={preview.file.file_name}>
                <Upload aria-hidden="true" />
                {t("project.task.filesDownload", { name: preview.file.file_name })}
              </a>
            </Button>
          )}
        </DialogContent>
      </Dialog>
    </section>
  );
}

/** A small image preview; one signed URL per image file, cached by its id. */
function AttachmentThumb({ file }: { file: TaskFile }) {
  const api = useTaskApiForBoard();
  const url = useQuery({
    queryKey: ["attachment-url", file.id],
    queryFn: async () => (await api.getAttachmentUrl(file.id)).url,
    staleTime: 10 * 60_000,
  });
  return url.data ? (
    <img src={url.data} alt="" className="size-10 rounded object-cover" />
  ) : (
    <span className="grid size-10 place-items-center rounded bg-muted">
      <ImageIcon aria-hidden="true" className="size-4 text-muted-foreground" />
    </span>
  );
}
