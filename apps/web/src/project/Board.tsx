import {
  DndContext,
  KeyboardSensor,
  PointerSensor,
  useDroppable,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import { SortableContext, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import type { Board, Column, Task } from "@samnak/core";
import { useQueryClient } from "@tanstack/react-query";
import { ArrowDown, ArrowUp, Check, GripVertical, MoreHorizontal, Pencil, Plus, Trash2 } from "lucide-react";
import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { NativeSelect } from "@/components/ui/native-select";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";
import { useNameOf } from "../chat/names";
import { FormError } from "../components/FormError";
import { useCurrentLocale, useT, type T } from "../i18n/useT";
import { errorKey } from "../lib/errors";
import { formatDateTime } from "../lib/format";
import { stretchedLink } from "../pages/module-ui";
import { taskStatusTones } from "../task/format";
import { invalidateBoard, useColumnCards, useProjectApi, useTaskApiForBoard } from "./api";

const taskStatuses = ["todo", "doing", "done"] as const;

/* eslint-disable react-hooks/refs -- dnd-kit's useSortable returns DOM refs and listener props that are meant for the rendered node. */

interface Props {
  board: Board;
  canManage: boolean;
  onOpenTask: (taskId: string) => void;
  onNewTask: (columnId?: string) => void;
}

/** null positions sort last, so a card without a place never jumps above the board. */
type BoundStatus = "todo" | "doing" | "done";

function boundKey(columns: Column[], columnId: string): BoundStatus | null {
  return (columns.find((c) => c.id === columnId)?.status_key as BoundStatus | null) ?? null;
}

function byPosition(a: Task, b: Task) {
  return (a.project_position ?? Number.MAX_SAFE_INTEGER) - (b.project_position ?? Number.MAX_SAFE_INTEGER);
}

/**
 * Where a dragged card lands: the index in the target column after removing the card itself.
 * Dropping onto a card places the moving card after it when dragging down the same column,
 * and before it when dragging up or across columns.
 */
export function cardDropIndex(original: Task[], taskId: string, overId: string): number {
  const filtered = original.filter((x) => x.id !== taskId);
  if (overId.startsWith("col:")) return filtered.length;
  const from = original.findIndex((x) => x.id === taskId);
  const overAt = original.findIndex((x) => x.id === overId);
  const at = filtered.findIndex((x) => x.id === overId);
  if (at < 0) return filtered.length;
  return from !== -1 && overAt !== -1 && from < overAt ? at + 1 : at;
}

/**
 * The Trello-like board (P-2, P-3, P-5): free-named columns of task cards. Each column loads its
 * own page of 100 with a Load more cursor. Cards move by drag, by the card menu and with the
 * keyboard (arrows move focus, Space opens Move to…), so the pointer is never the only way.
 */
export function ProjectBoard({ board, canManage, onOpenTask, onNewTask }: Props) {
  const t = useT();
  const queryClient = useQueryClient();
  const projectApi = useProjectApi();
  const taskApi = useTaskApiForBoard();
  const rootRef = useRef<HTMLDivElement>(null);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [moving, setMoving] = useState<{ task: Task; columnId: string } | null>(null);
  const [announce, setAnnounce] = useState("");
  const [columnDialog, setColumnDialog] = useState<{ mode: "add" } | { mode: "rename"; column: Column } | null>(null);
  const [statusColumn, setStatusColumn] = useState<Column | null>(null);
  const [deleting, setDeleting] = useState<Column | null>(null);
  const [now] = useState(() => Date.now());

  const columns = [...board.columns].sort((a, b) => a.position - b.position);
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    // The drag handle is a real button, so Space/arrows move a card without the pointer.
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  const columnName = (id: string | undefined) => columns.find((c) => c.id === id)?.name ?? "";

  async function move(task: Task, columnId: string, position: number) {
    try {
      await taskApi.moveTask(task.id, { column_id: columnId, position });
      setAnnounce(
        position >= 100000
          ? t("project.movedEnd", { title: task.title, column: columnName(columnId) })
          : t("project.moved", { title: task.title, column: columnName(columnId), position: position + 1 }),
      );
      invalidateBoard(queryClient);
    } catch {
      toast.error(t("project.moveFailed"));
    }
  }

  function onDragEnd(event: DragEndEvent) {
    setActiveId(null);
    const { active, over } = event;
    if (!over) return;
    const task = (active.data.current as { task?: Task } | undefined)?.task;
    if (!task) return;
    const data = over.data.current as { columnId?: string; sortable?: { index: number } } | undefined;
    const targetColumn = data?.columnId ?? (String(over.id).startsWith("col:") ? String(over.id).slice(4) : undefined);
    if (!targetColumn) return;
    // A card target carries its index in the target list; a column target appends past the end.
    const position = data?.sortable ? data.sortable.index : 100000;
    void move(task, targetColumn, position);
  }

  async function reorderColumns(column: Column, delta: -1 | 1) {
    const from = columns.findIndex((c) => c.id === column.id);
    const to = from + delta;
    if (from < 0 || to < 0 || to >= columns.length) return;
    const next = [...columns];
    [next[from], next[to]] = [next[to]!, next[from]!];
    try {
      await projectApi.reorderColumns(board.project.id, next.map((c) => c.id));
    } catch {
      toast.error(t("project.reorderFailed"));
    } finally {
      void queryClient.invalidateQueries({ queryKey: ["project"] });
    }
  }

  /** Arrow keys move between cards, Space opens Move to…, and the link keeps Enter. */
  function onCardKeyDown(e: KeyboardEvent<HTMLDivElement>, task: Task) {
    // Only the card's own title takes the board keys; the menu and drag handle keep theirs.
    if (!(e.target as HTMLElement).dataset.cardLink) return;
    if (e.key === " ") {
      // Read-only (archived) boards keep the link and focus keys, but no move dialog and no
      // native button activation: Space does nothing until the board is restored.
      e.preventDefault();
      if (!canManage) return;
      setMoving({ task, columnId: task.project_column_id ?? "" });
      return;
    }
    const direction =
      e.key === "ArrowDown" ? "down" : e.key === "ArrowUp" ? "up" : e.key === "ArrowRight" ? "right" : e.key === "ArrowLeft" ? "left" : null;
    if (!direction) return;
    const root = rootRef.current;
    if (!root) return;
    e.preventDefault();
    const columnId = task.project_column_id ?? columns[0]?.id;
    if (!columnId) return;
    const columnEl = root.querySelector(`[data-column-id="${columnId}"]`);
    const links = columnEl ? [...columnEl.querySelectorAll<HTMLAnchorElement>("[data-card-link]")] : [];
    const at = links.findIndex((a) => a.dataset.taskId === task.id);
    if (direction === "down" || direction === "up") {
      links[at + (direction === "down" ? 1 : -1)]?.focus();
      return;
    }
    const columnIndex = columns.findIndex((c) => c.id === columnId);
    const neighbour = columns[columnIndex + (direction === "right" ? 1 : -1)];
    if (!neighbour) return;
    const neighbourEl = root.querySelector(`[data-column-id="${neighbour.id}"]`);
    const neighbourLinks = neighbourEl ? [...neighbourEl.querySelectorAll<HTMLAnchorElement>("[data-card-link]")] : [];
    (neighbourLinks[Math.min(at, neighbourLinks.length - 1)] ?? neighbourEl?.querySelector<HTMLElement>("[data-column-menu]"))?.focus();
  }

  return (
    <div ref={rootRef} className="grid gap-3">
      <div aria-live="polite" className="sr-only">
        {announce}
      </div>
      <DndContext
        sensors={sensors}
        onDragStart={(e) => setActiveId(String(e.active.id))}
        onDragEnd={onDragEnd}
        accessibility={{
          screenReaderInstructions: { draggable: t("project.dnd.instructions") },
          announcements: {
            onDragStart: ({ active }) => t("project.dnd.start", { title: (active.data.current as { task?: Task })?.task?.title ?? "" }),
            onDragOver: ({ active, over }) => {
              const task = (active.data.current as { task?: Task } | undefined)?.task;
              const columnId = (over?.data.current as { columnId?: string } | undefined)?.columnId;
              return over && task ? t("project.dnd.over", { title: task.title, column: columnName(columnId) }) : "";
            },
            onDragEnd: ({ active }) => t("project.dnd.end", { title: (active.data.current as { task?: Task })?.task?.title ?? "" }),
            onDragCancel: ({ active }) => t("project.dnd.cancel", { title: (active.data.current as { task?: Task })?.task?.title ?? "" }),
          },
        }}
      >
        <div className="flex snap-x items-start gap-3 overflow-x-auto pb-2">
          {columns.map((column, index) => (
            <BoardColumn
              key={column.id}
              boardId={board.project.id}
              column={column}
              index={index}
              last={columns.length === 1}
              canManage={canManage}
              activeId={activeId}
              onOpenTask={onOpenTask}
              onNewTask={() => onNewTask(column.id)}
              onMove={(task) => setMoving({ task, columnId: column.id })}
              onMoveOne={(task, position) => void move(task, column.id, Math.max(0, position))}
              onEdit={() => setColumnDialog({ mode: "rename", column })}
              onStatus={() => setStatusColumn(column)}
              onMoveColumn={(delta) => void reorderColumns(column, delta)}
              onDelete={() => setDeleting(column)}
              onKeyDown={onCardKeyDown}
              now={now}
              t={t}
            />
          ))}
          {canManage && (
            <Button
              type="button"
              variant="outline"
              className="mt-9 h-11 shrink-0"
              onClick={() => setColumnDialog({ mode: "add" })}
            >
              <Plus />
              {t("project.column.add")}
            </Button>
          )}
        </div>
      </DndContext>

      {moving && (
        <MoveDialog
          task={moving.task}
          columnId={moving.columnId}
          columns={columns}
          onClose={() => setMoving(null)}
          onMove={(columnId, position) => {
            void move(moving.task, columnId, position);
            setMoving(null);
          }}
        />
      )}

      {columnDialog && (
        <ColumnDialog boardId={board.project.id} columns={columns} dialog={columnDialog} onClose={() => setColumnDialog(null)} />
      )}

      {statusColumn && (
        <ColumnStatusDialog boardId={board.project.id} column={columns.find((c) => c.id === statusColumn.id) ?? statusColumn} onClose={() => setStatusColumn(null)} />
      )}

      {deleting && (
        <DeleteColumnDialog
          boardId={board.project.id}
          column={deleting}
          columns={columns.filter((c) => c.id !== deleting.id)}
          onClose={() => setDeleting(null)}
        />
      )}
    </div>
  );
}

function BoardColumn({
  boardId,
  column,
  index,
  last,
  canManage,
  activeId,
  onOpenTask,
  onNewTask,
  onMove,
  onMoveOne,
  onEdit,
  onStatus,
  onMoveColumn,
  onDelete,
  onKeyDown,
  now,
  t,
}: {
  boardId: string;
  column: Column;
  index: number;
  last: boolean;
  canManage: boolean;
  activeId: string | null;
  onOpenTask: (id: string) => void;
  onNewTask: () => void;
  onMove: (task: Task) => void;
  /** The 0-based position in this column the card should take. */
  onMoveOne: (task: Task, position: number) => void;
  onEdit: () => void;
  onStatus: () => void;
  onMoveColumn: (delta: -1 | 1) => void;
  onDelete: () => void;
  onKeyDown: (e: KeyboardEvent<HTMLDivElement>, task: Task) => void;
  now: number;
  t: T;
}) {
  const locale = useCurrentLocale();
  const nameOf = useNameOf();
  const cards = useColumnCards(boardId, column);
  const { setNodeRef, isOver } = useDroppable({
    id: `col:${column.id}`,
    data: { columnId: column.id },
  });
  const tasks = [...(cards.data?.pages.flatMap((page) => page.items) ?? [])].sort(byPosition);
  const loaded = tasks.length;
  const focusRef = useRef<{ at: number } | null>(null);

  useEffect(() => {
    if (!focusRef.current) return;
    const at = focusRef.current.at;
    focusRef.current = null;
    const links = document.querySelectorAll<HTMLAnchorElement>(`[data-column-id="${column.id}"] [data-card-link]`);
    links[at]?.focus();
  }, [column.id, loaded]);

  async function loadMore() {
    focusRef.current = { at: loaded };
    await cards.fetchNextPage();
  }

  return (
    <section
      data-column-id={column.id}
      aria-label={column.name}
      className={cn("flex w-72 shrink-0 snap-start flex-col gap-2 rounded-lg border bg-muted/30 p-2", isOver && "ring-2 ring-primary/40")}
    >
      <header className="flex items-center gap-1 px-1">
        <h3 className="m-0 min-w-0 flex-1 truncate text-sm font-semibold">{column.name}</h3>
        <span className="text-xs text-muted-foreground tabular-nums" aria-hidden="true">
          {loaded}
        </span>
        {canManage && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button type="button" variant="ghost" size="icon-sm" data-column-menu aria-label={t("project.column.menu")}>
                <MoreHorizontal aria-hidden="true" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onSelect={onEdit}>
                <Pencil aria-hidden="true" />
                {t("project.column.rename")}
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={onStatus}>
                <Check aria-hidden="true" className={column.status_key ? undefined : "opacity-0"} />
                {t("project.column.status")}
              </DropdownMenuItem>
              <DropdownMenuItem disabled={index === 0} onSelect={() => onMoveColumn(-1)}>
                <ArrowUp aria-hidden="true" />
                {t("project.column.moveLeft")}
              </DropdownMenuItem>
              <DropdownMenuItem disabled={last} onSelect={() => onMoveColumn(1)}>
                <ArrowDown aria-hidden="true" />
                {t("project.column.moveRight")}
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem variant="destructive" disabled={last} onSelect={onDelete}>
                <Trash2 aria-hidden="true" />
                {t("project.column.delete")}
              </DropdownMenuItem>
              {last && <DropdownMenuLabel className="text-xs font-normal text-muted-foreground">{t("project.column.last")}</DropdownMenuLabel>}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </header>

      <div ref={setNodeRef} className="grid min-h-16 gap-2">
        {cards.isPending && (
          <div role="status" className="grid gap-2">
            <span className="sr-only">{t("loading")}</span>
            <Skeleton className="h-20 w-full" />
            <Skeleton className="h-20 w-full" />
          </div>
        )}
        {cards.isError && (
          <div role="alert" className="grid gap-2 rounded-md border border-destructive/40 p-2 text-xs text-destructive">
            <p className="m-0">{t("project.column.loadError")}</p>
            <Button type="button" variant="outline" size="sm" onClick={() => void cards.refetch()}>
              {t("retry")}
            </Button>
          </div>
        )}
        {cards.isSuccess && tasks.length === 0 && <p className="m-0 px-1 py-2 text-xs text-muted-foreground">{t("project.board.empty")}</p>}
        <SortableContext items={tasks.map((x) => x.id)} strategy={verticalListSortingStrategy}>
          {tasks.map((task) => (
            <BoardCard
              key={task.id}
              task={task}
              canManage={canManage}
              overlay={activeId === task.id}
              onOpenTask={onOpenTask}
              onMove={() => onMove(task)}
              onMoveOne={(delta) => onMoveOne(task, tasks.findIndex((x) => x.id === task.id) + delta)}
              onKeyDown={onKeyDown}
              now={now}
              t={t}
              locale={locale}
              nameOf={nameOf}
            />
          ))}
        </SortableContext>
      </div>

      {cards.hasNextPage && (
        <div className="grid gap-1 px-1">
          <p className="m-0 text-xs text-muted-foreground">{t("project.column.countLoaded", { n: loaded })}</p>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="h-11 w-full"
            aria-label={t("project.column.loadMore", { name: column.name })}
            aria-busy={cards.isFetchingNextPage}
            disabled={cards.isFetchingNextPage}
            onClick={() => void loadMore()}
          >
            {cards.isFetchingNextPage ? t("loading") : t("project.loadMore")}
          </Button>
        </div>
      )}

      {canManage && (
        <Button type="button" variant="ghost" size="sm" className="justify-start" onClick={onNewTask}>
          <Plus aria-hidden="true" />
          {t("project.addCard")}
        </Button>
      )}
    </section>
  );
}

function BoardCard({
  task,
  canManage,
  overlay,
  onOpenTask,
  onMove,
  onMoveOne,
  onKeyDown,
  now,
  t,
  locale,
  nameOf,
}: {
  task: Task;
  canManage: boolean;
  overlay: boolean;
  onOpenTask: (id: string) => void;
  onMove: () => void;
  onMoveOne: (delta: -1 | 1) => void;
  onKeyDown: (e: KeyboardEvent<HTMLDivElement>, task: Task) => void;
  now: number;
  t: T;
  locale: string;
  nameOf: (id: string) => string;
}) {
  const sortable = useSortable({ id: task.id, data: { task, columnId: task.project_column_id }, disabled: !canManage });
  const style = { transform: CSS.Translate.toString(sortable.transform), transition: sortable.transition };
  const tone = taskStatusTones[task.status];
  const due = task.due_at ? formatDateTime(task.due_at, locale) : null;
  const overdue = task.due_at ? new Date(task.due_at).getTime() < now && task.status !== "done" : false;

  return (
    <div
      ref={sortable.setNodeRef}
      style={style}
      className={cn("relative rounded-lg border bg-card p-3 text-sm shadow-sm", overlay && "opacity-50", sortable.isDragging && "z-10 opacity-80")}
      onKeyDown={(e) => onKeyDown(e, task)}
    >
      <div className="flex items-start gap-2">
        {canManage && (
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            className="relative z-10 -ml-2 -mt-2 shrink-0 cursor-grab text-muted-foreground"
            aria-label={t("project.card.drag")}
            {...sortable.attributes}
            aria-roledescription={t("project.dnd.role")}
            {...sortable.listeners}
          >
            <GripVertical aria-hidden="true" />
          </Button>
        )}
        <div className="min-w-0 flex-1">
          <p className="m-0 font-medium break-words">
            <button
              type="button"
              data-card-link
              data-task-id={task.id}
              className={cn("text-left outline-none after:absolute after:inset-0 after:content-[''] focus-visible:underline", stretchedLink)}
              onClick={() => onOpenTask(task.id)}
            >
              {task.title}
            </button>
          </p>
          <p className="m-0 mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
            <span className="inline-flex items-center gap-1">
              <span aria-hidden="true" className={cn("size-2 rounded-full", tone.bar.replace("border-l-", "bg-"))} />
              {task.assignee_id ? nameOf(task.assignee_id) : t("project.task.unassigned")}
            </span>
            {due && <span className={cn(overdue && "text-destructive")}>{overdue ? t("project.card.overdue") : due}</span>}
            <Badge variant="outline">{t(`task.priority.${task.priority}`)}</Badge>
            <Badge variant={tone.badge} className={tone.text}>
              {t(`task.status.${task.status}`)}
            </Badge>
          </p>
        </div>
        {canManage && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button type="button" variant="ghost" size="icon-sm" className="relative z-10 shrink-0" aria-label={t("project.moveMenu")}>
                <MoreHorizontal aria-hidden="true" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onSelect={onMove}>{t("project.moveTo")}</DropdownMenuItem>
              <DropdownMenuItem onSelect={() => onMoveOne(-1)}>
                <ArrowUp aria-hidden="true" />
                {t("project.moveUp")}
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => onMoveOne(1)}>
                <ArrowDown aria-hidden="true" />
                {t("project.moveDown")}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>
    </div>
  );
}

function MoveDialog({
  task,
  columnId: initial,
  columns,
  onClose,
  onMove,
}: {
  task: Task;
  columnId: string;
  columns: Column[];
  onClose: () => void;
  onMove: (columnId: string, position: number) => void;
}) {
  const t = useT();
  const [columnId, setColumnId] = useState(initial || columns[0]?.id || "");
  const [place, setPlace] = useState(1);
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>{t("project.moveTo")}</DialogTitle>
          <DialogDescription>{task.title}</DialogDescription>
        </DialogHeader>
        <div className="grid gap-3">
          <label className="grid gap-1 text-sm">
            <span>{t("project.moveColumn")}</span>
            <NativeSelect value={columnId} onChange={(e) => setColumnId(e.target.value)}>
              {columns.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </NativeSelect>
          </label>
          {boundKey(columns, columnId) && (
            <p className="m-0 text-xs text-muted-foreground">
              {t("project.moveBoundHint", { status: t(`task.status.${boundKey(columns, columnId) as BoundStatus}`) })}
            </p>
          )}
          <label className="grid gap-1 text-sm">
            <span>{t("project.movePosition")}</span>
            <Input type="number" min={1} value={place} onChange={(e) => setPlace(Math.max(1, Number(e.target.value) || 1))} />
          </label>
        </div>
        <DialogFooter>
          <Button type="button" variant="outline" onClick={onClose}>
            {t("cancel")}
          </Button>
          <Button type="button" onClick={() => onMove(columnId, Math.max(0, place - 1))}>
            {t("project.moveConfirm")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function ColumnDialog({
  boardId,
  columns,
  dialog,
  onClose,
}: {
  boardId: string;
  columns: Column[];
  dialog: { mode: "add" } | { mode: "rename"; column: Column };
  onClose: () => void;
}) {
  const t = useT();
  const api = useProjectApi();
  const queryClient = useQueryClient();
  const existing = dialog.mode === "rename" ? dialog.column.name : "";
  const [name, setName] = useState(existing);
  const [failed, setFailed] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    const clean = name.trim();
    if (clean === "") return setFailed(t("project.column.nameRequired"));
    if (columns.some((c) => c.name.toLocaleLowerCase() === clean.toLocaleLowerCase() && c.id !== (dialog.mode === "rename" ? dialog.column.id : ""))) {
      return setFailed(t("project.column.duplicate"));
    }
    setSaving(true);
    setFailed(null);
    try {
      if (dialog.mode === "add") await api.createColumn(boardId, { name: clean });
      else await api.updateColumn(boardId, dialog.column.id, { name: clean });
      toast.success(t(dialog.mode === "add" ? "project.column.added" : "project.column.renamed"));
      onClose();
    } catch (err) {
      setFailed((err as { status?: number }).status === 409 ? t("project.column.duplicate") : t(errorKey(err)));
    } finally {
      setSaving(false);
      void queryClient.invalidateQueries({ queryKey: ["project"] });
    }
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>{t(dialog.mode === "add" ? "project.column.new" : "project.column.rename")}</DialogTitle>
        </DialogHeader>
        <form onSubmit={submit} noValidate className="grid gap-4">
          <label className="grid gap-1 text-sm">
            <span>{t("project.column.name")}</span>
            <Input autoFocus value={name} maxLength={60} onChange={(e) => setName(e.target.value)} />
          </label>
          <FormError message={failed} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              {t("cancel")}
            </Button>
            <Button type="submit" disabled={saving}>
              {t("save")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function ColumnStatusDialog({ boardId, column, onClose }: { boardId: string; column: Column; onClose: () => void }) {
  const t = useT();
  const api = useProjectApi();
  const queryClient = useQueryClient();
  const [value, setValue] = useState(column.status_key ?? "");
  const [saving, setSaving] = useState(false);
  const [failed, setFailed] = useState<string | null>(null);

  async function save() {
    setSaving(true);
    setFailed(null);
    try {
      await api.updateColumn(boardId, column.id, { status_key: (value || null) as "todo" | "doing" | "done" | null });
      toast.success(t("project.column.statusSaved"));
      void queryClient.invalidateQueries({ queryKey: ["project"] });
      onClose();
    } catch (err) {
      setFailed(t(errorKey(err)));
    } finally {
      setSaving(false);
    }
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>{t("project.column.status")}</DialogTitle>
          <DialogDescription>{column.name}</DialogDescription>
        </DialogHeader>
        <div className="grid gap-3">
          <label className="grid gap-1 text-sm">
            <span>{t("project.column.status")}</span>
            <NativeSelect value={value} onChange={(e) => setValue(e.target.value)}>
              <option value="">{t("project.column.statusNone")}</option>
              {taskStatuses.map((status) => (
                <option key={status} value={status}>
                  {t(`task.status.${status}`)}
                </option>
              ))}
            </NativeSelect>
          </label>
          <p className="m-0 text-xs text-muted-foreground">{t("project.column.statusHint")}</p>
          <FormError message={failed} />
        </div>
        <DialogFooter>
          <Button type="button" variant="outline" onClick={onClose}>
            {t("cancel")}
          </Button>
          <Button type="button" disabled={saving} onClick={() => void save()}>
            {t("save")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function DeleteColumnDialog({
  boardId,
  column,
  columns,
  onClose,
}: {
  boardId: string;
  column: Column;
  columns: Column[];
  onClose: () => void;
}) {
  const t = useT();
  const api = useProjectApi();
  const queryClient = useQueryClient();
  const [target, setTarget] = useState(columns[0]?.id ?? "");
  const [saving, setSaving] = useState(false);
  const [failed, setFailed] = useState<string | null>(null);

  async function remove() {
    setSaving(true);
    setFailed(null);
    try {
      await api.deleteColumn(boardId, column.id, target || undefined);
      toast.success(t("project.column.deleted"));
      onClose();
    } catch (err) {
      setFailed((err as { status?: number }).status === 409 ? t("project.column.hasCards") : t(errorKey(err)));
    } finally {
      setSaving(false);
      invalidateBoard(queryClient);
    }
  }

  const targetName = columns.find((c) => c.id === target)?.name ?? "";
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t("project.column.deleteTitle", { name: column.name })}</DialogTitle>
          <DialogDescription>{t("project.column.deleteBody", { target: targetName })}</DialogDescription>
        </DialogHeader>
        <div className="grid gap-3">
          <label className="grid gap-1 text-sm">
            <span>{t("project.column.moveCardsTo")}</span>
            <NativeSelect value={target} onChange={(e) => setTarget(e.target.value)}>
              {columns.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </NativeSelect>
          </label>
          <FormError message={failed} />
        </div>
        <DialogFooter>
          <Button type="button" variant="outline" onClick={onClose}>
            {t("cancel")}
          </Button>
          <Button type="button" variant="destructive" disabled={saving || !target} onClick={() => void remove()}>
            {t("project.column.deleteConfirm")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
