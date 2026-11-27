import { ArchiveRestore, Archive, FolderKanban, Plus, Search } from "lucide-react";
import { useState } from "react";
import { Link, useSearchParams } from "react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { EmptyState } from "../components/EmptyState";
import { Page } from "../components/Page";
import { useCurrentLocale, useT } from "../i18n/useT";
import { errorKey } from "../lib/errors";
import { formatDateTime } from "../lib/format";
import { useNameOf } from "../chat/names";
import { useMe, useWorkspaces } from "../state/queries";
import { ArchiveProjectDialog } from "./ArchiveProjectDialog";
import { CreateProjectDialog } from "./CreateProjectDialog";
import { useProjectApi, useProjects, type ProjectFilter } from "./api";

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

/** Workspace projects: live and archived, with counts from the list response (P5). */
export function Projects() {
  const t = useT();
  const locale = useCurrentLocale();
  const nameOf = useNameOf();
  const me = useMe().data;
  const { current } = useWorkspaces();
  const api = useProjectApi();
  const queryClient = useQueryClient();
  const [search, setSearch] = useSearchParams();
  const filter: ProjectFilter = search.get("filter") === "archived" ? "archived" : "all";
  const projects = useProjects(filter);
  const [query, setQuery] = useState("");
  const [creating, setCreating] = useState(false);
  const [archiving, setArchiving] = useState<string | null>(null);

  const canCreate = current !== null && current.role !== "guest";
  const items = projects.data ?? [];
  const needle = query.trim().toLocaleLowerCase();
  const shown = items.filter((p) => !needle || p.name.toLocaleLowerCase().includes(needle));

  const restore = useMutation({
    mutationFn: (id: string) => api.restoreProject(id),
    onSuccess: () => {
      toast.success(t("project.restored"));
      return Promise.all([
        queryClient.invalidateQueries({ queryKey: ["projects"] }),
        queryClient.invalidateQueries({ queryKey: ["project"] }),
      ]);
    },
  });

  function setFilter(next: ProjectFilter) {
    const params = new URLSearchParams(search);
    if (next === "archived") params.set("filter", "archived");
    else params.delete("filter");
    setSearch(params, { replace: true });
  }

  function canManage(createdBy: string) {
    return createdBy === me?.id || current?.role === "owner" || current?.role === "admin";
  }

  return (
    <Page
      title={t("project.title")}
      width="wide"
      actions={
        canCreate ? (
          <Button type="button" onClick={() => setCreating(true)}>
            <Plus />
            {t("project.new")}
          </Button>
        ) : undefined
      }
    >
      <div className="flex flex-wrap items-center gap-2">
        <div role="tablist" aria-label={t("project.title")} className="inline-flex rounded-lg bg-muted p-0.5">
          {(["all", "archived"] as const).map((value) => (
            <button
              key={value}
              type="button"
              role="tab"
              aria-selected={filter === value}
              onClick={() => setFilter(value)}
              className="rounded-md px-3 py-1 text-sm font-medium text-muted-foreground outline-none aria-selected:bg-background aria-selected:text-foreground aria-selected:shadow-sm focus-visible:ring-2 focus-visible:ring-ring"
            >
              {t(value === "all" ? "project.filter.all" : "project.filter.archived")}
            </button>
          ))}
        </div>
        {items.length > 0 && (
          <div role="search" className="relative min-w-48 flex-1 sm:max-w-sm">
            <Search aria-hidden="true" className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              type="search"
              aria-label={t("project.search")}
              placeholder={t("project.search")}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => e.key === "Escape" && setQuery("")}
              className="pl-8"
            />
          </div>
        )}
      </div>

      {projects.isPending && (
        <div role="status" className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          <span className="sr-only">{t("loading")}</span>
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-28 w-full" />
          ))}
        </div>
      )}
      {projects.isError && (
        <div role="alert" className="flex flex-wrap items-center gap-2 text-sm text-destructive">
          <p className="m-0">{t(errorKey(projects.error, { 403: "project.loadError" }))}</p>
          <Button type="button" variant="outline" size="sm" onClick={() => void projects.refetch()}>
            {t("retry")}
          </Button>
        </div>
      )}
      {projects.isSuccess && items.length === 0 && filter === "archived" && (
        <EmptyState
          icon={FolderKanban}
          title={t("project.archivedEmpty")}
          action={
            <Button type="button" variant="outline" size="sm" onClick={() => setFilter("all")}>
              {t("project.archivedEmptyBack")}
            </Button>
          }
        />
      )}
      {projects.isSuccess && items.length === 0 && filter === "all" && (
        <EmptyState icon={FolderKanban} title={t("project.empty")} description={t("project.emptyBody")} />
      )}
      {items.length > 0 && shown.length === 0 && (
        <p role="status" className="m-0 text-sm text-muted-foreground">
          {t("project.noneFound", { query })}
        </p>
      )}

      {shown.length > 0 && (
        <ul className="m-0 grid list-none gap-3 p-0 sm:grid-cols-2 lg:grid-cols-3">
          {shown.map((project) => {
            const status = asStatus(project.status);
            const archived = project.archived_at !== null;
            return (
              <li key={project.id}>
                <Card className="relative flex h-full flex-col gap-2 p-4">
                  <div className="flex items-start justify-between gap-2">
                    <h2 className="m-0 min-w-0 flex-1 text-base font-semibold break-words">
                      <Link
                        to={`/projects/${project.id}`}
                        className="outline-none after:absolute after:inset-0 after:content-[''] focus-visible:underline"
                      >
                        {project.name}
                      </Link>
                    </h2>
                    <Badge variant="outline" className={statusTones[status]}>
                      {t(statusKey[status])}
                    </Badge>
                    {archived && <Badge variant="secondary">{t("project.archived")}</Badge>}
                  </div>
                  <p className="m-0 text-sm text-muted-foreground">
                    {t("project.creator", { name: nameOf(project.created_by) })}
                    {project.due_at && <> · {t("project.dueOn", { date: formatDateTime(project.due_at, locale) })}</>}
                  </p>
                  <p className="m-0 text-sm">
                    {t("project.counts", { tasks: project.task_count, tickets: project.ticket_count })}
                  </p>
                  {canManage(project.created_by) && (
                    <div className="relative z-10 mt-auto flex justify-end">
                      {archived ? (
                        <Button type="button" variant="outline" size="sm" disabled={restore.isPending} onClick={() => restore.mutate(project.id)}>
                          <ArchiveRestore aria-hidden="true" />
                          {t("project.restore")}
                        </Button>
                      ) : (
                        <Button type="button" variant="ghost" size="sm" onClick={() => setArchiving(project.id)}>
                          <Archive aria-hidden="true" />
                          {t("project.archive")}
                        </Button>
                      )}
                    </div>
                  )}
                </Card>
              </li>
            );
          })}
        </ul>
      )}

      <CreateProjectDialog open={creating} onOpenChange={setCreating} />
      <ArchiveProjectDialog
        project={items.find((p) => p.id === archiving) ?? null}
        open={archiving !== null}
        onOpenChange={(open) => !open && setArchiving(null)}
      />
    </Page>
  );
}
