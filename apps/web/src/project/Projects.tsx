import { FolderKanban, Plus, Search } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router";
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
import { useWorkspaces } from "../state/queries";
import { CreateProjectDialog } from "./CreateProjectDialog";
import { useProjects } from "./api";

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

/** Workspace projects (P-1, project list). Cards carry no counts: those need extra queries per card. */
export function Projects() {
  const t = useT();
  const locale = useCurrentLocale();
  const nameOf = useNameOf();
  const { current } = useWorkspaces();
  const projects = useProjects();
  const [query, setQuery] = useState("");
  const [creating, setCreating] = useState(false);

  const items = projects.data ?? [];
  const needle = query.trim().toLocaleLowerCase();
  const shown = items.filter((p) => !needle || p.name.toLocaleLowerCase().includes(needle));
  // Any workspace role except guest creates a project (P-8).
  const canCreate = current !== null && current.role !== "guest";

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
      {items.length > 0 && (
        <div role="search" className="relative max-w-sm">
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
      {projects.isSuccess && items.length === 0 && <EmptyState icon={FolderKanban} title={t("project.empty")} description={t("project.emptyBody")} />}
      {items.length > 0 && shown.length === 0 && (
        <p role="status" className="m-0 text-sm text-muted-foreground">
          {t("project.noneFound", { query })}
        </p>
      )}

      {shown.length > 0 && (
        <ul className="m-0 grid list-none gap-3 p-0 sm:grid-cols-2 lg:grid-cols-3">
          {shown.map((project) => (
            <li key={project.id}>
              <Link to={`/projects/${project.id}`} className="block rounded-lg outline-none focus-visible:ring-2 focus-visible:ring-ring">
                <Card className="h-full gap-2 p-4 transition-colors hover:bg-accent/40">
                  <div className="flex items-start justify-between gap-2">
                    <h2 className="m-0 min-w-0 flex-1 text-base font-semibold break-words">{project.name}</h2>
                    <Badge
                      variant="outline"
                      className={statusTones[(statuses.find((s) => s === project.status) ?? "active") as StatusKey]}
                    >
                      {t(statusKey[(statuses.find((s) => s === project.status) ?? "active") as StatusKey])}
                    </Badge>
                  </div>
                  <p className="m-0 text-sm text-muted-foreground">
                    {t("project.creator", { name: nameOf(project.created_by) })}
                    {project.due_at && <> · {t("project.dueOn", { date: formatDateTime(project.due_at, locale) })}</>}
                  </p>
                </Card>
              </Link>
            </li>
          ))}
        </ul>
      )}

      <CreateProjectDialog open={creating} onOpenChange={setCreating} />
    </Page>
  );
}
