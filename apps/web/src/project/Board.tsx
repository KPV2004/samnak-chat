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
import type { Board, Column, Task, TaskPage } from "@samnak/core";
import { useQueryClient } from "@tanstack/react-query";
import { ArrowDown, ArrowUp, GripVertical, MoreHorizontal, Pencil, Plus, Trash2 } from "lucide-react";
import { useRef, useState, type FormEvent, type KeyboardEvent } from "react";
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
import { cn } from "@/lib/utils";
import { useNameOf } from "../chat/names";
import { FormError } from "../components/FormError";
import { useCurrentLocale, useT, type T } from "../i18n/useT";
import { errorKey } from "../lib/errors";
import { formatDateTime } from "../lib/format";
import { stretchedLink } from "../pages/module-ui";
import { useSessionState } from "../state/session";
import { taskStatusTones } from "../task/format";
import { cardsKey, useProjectApi, useTaskApiForBoard } from "./api";

/* eslint-disable react-hooks/refs -- dnd-kit's useSortable returns DOM refs and listener props that are meant for the rendered node. */

interface Props {
  board: Board;
  tasks: Task[];
  canManage: boolean;
  onOpenTask: (taskId: string) => void;
  onNewTask: (columnId: string) => void;
}

/**
 * The Trello-like board (P-2, P-3, P-5): free-named columns of task cards. Cards move by drag,
 * by the card menu and with the keyboard (arrows move focus, Space opens Move to…), so the
 * pointer is never the only way.
 */
export function ProjectBoard({ board, tasks, canManage, onOpenTask, onNewTask }: Props) {
  const t = useT();
  const locale = useCurrentLocale();
  const nameOf = useNameOf();
  const queryClient = useQueryClient();
  const { workspaceId } = useSessionState();
  const projectApi = useProjectApi();
  const taskApi = useTaskApiForBoard();
  const rootRef = useRef<HTMLDivElement>(null);
  const [activeId, setActiveId] = useState<string | null>(null);
  // One clock for the whole board, so "overdue" does not change within a render pass.
  const [now] = useState(() => Date.now());
  const [moving, setMoving] = useState<Task | null>(null);
  const [announce, setAnnounce] = useState("");
  const [columnDialog, setColumnDialog] = useState<{ mode: "add" } | { mode: "rename"; column: Column } | null>(null);
  const [deleting, setDeleting] = useState<Column | null>(null);

  const columns = [...board.columns].sort((a, b) => a.position - b.position);
  const byColumn = new Map<string, Task[]>(columns.map((c) => [c.id, []]));
  const unplaced: Task[] = [];
  for (const task of tasks) {
    const list = task.project_column_id ? byColumn.get(task.project_column_id) : undefined;
    if (list) list.push(task);
    else unplaced.push(task);
  }
  for (const list of byColumn.values()) list.sort(byPosition);

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    // The drag handle is a real button, so Space/arrows move a card without the pointer.
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );
  const titleOf = (id: string | number) => tasks.find((x) => x.id === String(id))?.title ?? "";
  const columnOf = (id: string | number) => {
    const task = tasks.find((x) => x.id === String(id));
    return columns.find((c) => c.id === task?.project_column_id)?.name ?? "";
  };
  const cards = cardsKey(workspaceId, board.project.id);

  /** Shows the move at once, then refetches whatever the server settled on. */
  async function move(task: Task, columnId: string, position: number) {
    const before = queryClient.getQueryData<TaskPage>(cards);
    queryClient.setQueryData<TaskPage>(cards, (old) => (old ? { ...old, items: place(old.items, task, columnId, position) } : old));
    try {
      await taskApi.moveTask(task.id, { column_id: columnId, position });
      const column = columns.find((c) => c.id === columnId);
      setAnnounce(t("project.moved", { title: task.title, column: column?.name ?? "", position: position + 1 }));
    } catch {
      toast.error(t("project.moveFailed"));
      if (before) queryClient.setQueryData(cards, before);
    } finally {
      void queryClient.invalidateQueries({ queryKey: cards });
    }
  }

  function onDragEnd(event: DragEndEvent) {
    setActiveId(null);
    const { active, over } = event;
    if (!over) return;
    const task = tasks.find((x) => x.id === active.id);
    if (!task) return;
    const overId = String(over.id);
    const targetColumn = overId.startsWith("col:")
      ? overId.slice(4)
      : tasks.find((x) => x.id === overId)?.project_column_id ?? task.project_column_id;
    if (!targetColumn) return;
    const original = byColumn.get(targetColumn) ?? [];
    void move(task, targetColumn, cardDropIndex(original, task.id, overId));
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
      e.preventDefault();
      setMoving(task);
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
      const next = links[at + (direction === "down" ? 1 : -1)];
      next?.focus();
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
            onDragStart: ({ active }) => t("project.dnd.start", { title: titleOf(active.id) }),
            onDragOver: ({ active, over }) =>
              over ? t("project.dnd.over", { title: titleOf(active.id), column: columnOf(over.id) || columnOf(active.id) }) : "",
            onDragEnd: ({ active }) => t("project.dnd.end", { title: titleOf(active.id) }),
            onDragCancel: ({ active }) => t("project.dnd.cancel", { title: titleOf(active.id) }),
          },
        }}
      >
        <div className="flex snap-x items-start gap-3 overflow-x-auto pb-2">
          {columns.map((column, index) => {
            const list = byColumn.get(column.id) ?? [];
            return (
              <BoardColumn
                key={column.id}
                column={column}
                index={index}
                last={columns.length === 1}
                canManage={canManage}
                tasks={list}
                activeId={activeId}
                onOpenTask={onOpenTask}
                onNewTask={() => onNewTask(column.id)}
                onMove={(task) => setMoving(task)}
                onMoveOne={(task, delta) => {
                  const at = list.findIndex((x) => x.id === task.id);
                  const to = at + delta;
                  if (to < 0 || to >= list.length) return;
                  void move(task, column.id, to);
                }}
                onEdit={() => setColumnDialog({ mode: "rename", column })}
                onMoveColumn={(delta) => void reorderColumns(column, delta)}
                onDelete={() => setDeleting(column)}
                onKeyDown={onCardKeyDown}
                now={now}
                t={t}
                locale={locale}
                nameOf={nameOf}
              />
            );
          })}

          {canManage && (
            <Button
              type="button"
              variant="outline"
              className="mt-9 h-auto shrink-0 py-3"
              onClick={() => setColumnDialog({ mode: "add" })}
            >
              <Plus />
              {t("project.column.add")}
            </Button>
          )}
        </div>
      </DndContext>

      {unplaced.length > 0 && (
        <section aria-label={t("project.board.unplaced")} className="grid gap-2">
          <h3 className="m-0 text-sm font-semibold text-muted-foreground">{t("project.board.unplaced")}</h3>
          <ul className="m-0 grid list-none gap-2 p-0 sm:grid-cols-2 lg:grid-cols-3">
            {unplaced.map((task) => (
              <li key={task.id}>
                <BoardCard
                  task={task}
                  canManage={canManage}
                  overlay={false}
                  onOpenTask={onOpenTask}
                  onMove={() => setMoving(task)}
                  onMoveOne={(delta) => {
                    const at = unplaced.findIndex((x) => x.id === task.id);
                    const to = at + delta;
                    if (to < 0 || to >= unplaced.length) return;
                    const column = columns[0];
                    if (column) void move(task, column.id, to);
                  }}
                  onKeyDown={onCardKeyDown}
                  now={now}
                  t={t}
                  locale={locale}
                  nameOf={nameOf}
                />
              </li>
            ))}
          </ul>
        </section>
      )}

      {tasks.length === 0 && (
        <p className="m-0 rounded-lg border border-dashed p-6 text-center text-sm text-muted-foreground">
          {t("project.board.empty")} — {t("project.board.emptyBody")}
        </p>
      )}

      {moving && (
        <MoveDialog
          task={moving}
          columns={columns}
          // The moving card is not one of the slots it can be placed into.
          counts={Object.fromEntries(
            columns.map((c) => [c.id, (byColumn.get(c.id) ?? []).filter((x) => x.id !== moving.id).length]),
          )}
          onClose={() => setMoving(null)}
          onMove={(columnId, position) => {
            void move(moving, columnId, position);
            setMoving(null);
          }}
        />
      )}

      {columnDialog && (
        <ColumnDialog
          boardId={board.project.id}
          columns={columns}
          dialog={columnDialog}
          onClose={() => setColumnDialog(null)}
        />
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

function byPosition(a: Task, b: Task) {
  return (a.project_position ?? 0) - (b.project_position ?? 0);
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

/** The cards after moving `task` into `columnId` at `position`, with positions renumbered. */
function place(items: Task[], task: Task, columnId: string, position: number): Task[] {
  const source = items.filter((x) => x.id !== task.id);
  const moving: Task = { ...task, project_column_id: columnId };
  const target = source.filter((x) => x.project_column_id === columnId).sort(byPosition);
  target.splice(Math.min(position, target.length), 0, moving);
  const positioned = new Map(target.map((x, i) => [x.id, i]));
  return source
    .map((x) => (x.project_column_id === columnId ? { ...x, project_position: positioned.get(x.id) ?? x.project_position } : x))
    .concat({ ...moving, project_position: positioned.get(moving.id) ?? position });
}

function BoardColumn({
  column,
  index,
  last,
  canManage,
  tasks,
  activeId,
  onOpenTask,
  onNewTask,
  onMove,
  onMoveOne,
  onEdit,
  onMoveColumn,
  onDelete,
  onKeyDown,
  now,
  t,
  locale,
  nameOf,
}: {
  column: Column;
  index: number;
  last: boolean;
  canManage: boolean;
  tasks: Task[];
  activeId: string | null;
  onOpenTask: (id: string) => void;
  onNewTask: () => void;
  onMove: (task: Task) => void;
  onMoveOne: (task: Task, delta: -1 | 1) => void;
  onEdit: () => void;
  onMoveColumn: (delta: -1 | 1) => void;
  onDelete: () => void;
  onKeyDown: (e: KeyboardEvent<HTMLDivElement>, task: Task) => void;
  now: number;
  t: T;
  locale: string;
  nameOf: (id: string) => string;
}) {
  const { setNodeRef, isOver } = useDroppable({ id: `col:${column.id}` });
  return (
    <section
      data-column-id={column.id}
      aria-label={column.name}
      className={cn("flex w-72 shrink-0 snap-start flex-col gap-2 rounded-lg border bg-muted/30 p-2", isOver && "ring-2 ring-primary/40")}
    >
      <header className="flex items-center gap-1 px-1">
        <h3 className="m-0 min-w-0 flex-1 truncate text-sm font-semibold">{column.name}</h3>
        <span className="text-xs text-muted-foreground tabular-nums" aria-hidden="true">
          {tasks.length}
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
        <SortableContext items={tasks.map((x) => x.id)} strategy={verticalListSortingStrategy}>
          {tasks.map((task) => (
            <BoardCard
              key={task.id}
              task={task}
              canManage={canManage}
              overlay={activeId === task.id}
              onOpenTask={onOpenTask}
              onMove={() => onMove(task)}
              onMoveOne={(delta) => onMoveOne(task, delta)}
              onKeyDown={onKeyDown}
              now={now}
              t={t}
              locale={locale}
              nameOf={nameOf}
            />
          ))}
        </SortableContext>
      </div>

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
  const sortable = useSortable({ id: task.id, disabled: !canManage });
  const style = { transform: CSS.Translate.toString(sortable.transform), transition: sortable.transition };
  const tone = taskStatusTones[task.status];
  const due = task.due_at ? formatDateTime(task.due_at, locale) : null;
  const overdue = task.due_at ? new Date(task.due_at).getTime() < now && task.status !== "done" : false;

  return (
    <div
      ref={sortable.setNodeRef}
      style={style}
      className={cn(
        "relative rounded-lg border bg-card p-3 text-sm shadow-sm",
        overlay && "opacity-50",
        sortable.isDragging && "z-10 opacity-80",
      )}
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
            {due && (
              <span className={cn(overdue && "text-destructive")}>
                {overdue ? t("project.card.overdue") : due}
              </span>
            )}
            <Badge variant="outline">{t(`task.priority.${task.priority}`)}</Badge>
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
  columns,
  counts,
  onClose,
  onMove,
}: {
  task: Task;
  columns: Column[];
  counts: Record<string, number>;
  onClose: () => void;
  onMove: (columnId: string, position: number) => void;
}) {
  const t = useT();
  const [columnId, setColumnId] = useState(task.project_column_id ?? columns[0]?.id ?? "");
  // 1-based in the form; the API counts from 0 and appends past the end.
  const [place, setPlace] = useState(() => {
    const at = columns.find((c) => c.id === task.project_column_id);
    return at ? Math.max(1, counts[at.id] ?? 1) : 1;
  });
  const max = Math.max(1, (counts[columnId] ?? 0) + 1);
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
            <NativeSelect
              value={columnId}
              onChange={(e) => {
                setColumnId(e.target.value);
                setPlace(Math.max(1, (counts[e.target.value] ?? 0) + 1));
              }}
            >
              {columns.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </NativeSelect>
          </label>
          <label className="grid gap-1 text-sm">
            <span>{t("project.movePosition")}</span>
            <NativeSelect value={String(place)} onChange={(e) => setPlace(Number(e.target.value))}>
              {Array.from({ length: max }, (_, i) => (
                <option key={i} value={i + 1}>
                  {i + 1}
                </option>
              ))}
            </NativeSelect>
          </label>
        </div>
        <DialogFooter>
          <Button type="button" variant="outline" onClick={onClose}>
            {t("cancel")}
          </Button>
          <Button type="button" onClick={() => onMove(columnId, Math.max(0, Math.min(place - 1, max - 1)))}>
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
      void queryClient.invalidateQueries({ queryKey: ["project"] });
      void queryClient.invalidateQueries({ queryKey: ["project-cards"] });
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
