import type { Ticket } from "@samnak/core";
import { useInfiniteQuery } from "@tanstack/react-query";
import { LifeBuoy } from "lucide-react";
import { Link } from "react-router";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { AccountLoadError } from "../components/AccountStates";
import { EmptyState } from "../components/EmptyState";
import { useCurrentLocale, useT } from "../i18n/useT";
import { formatDateTime } from "../lib/format";
import { DataList, DataRow, ListLoading, LoadMore, stretchedLink } from "../pages/module-ui";
import { useHelpdeskApi } from "../helpdesk/api";
import { statusKeys, statusTones } from "../helpdesk/format";
import { useSessionState } from "../state/session";

/**
 * The tickets linked to a board (P5). The server applies the ticket visibility it already had,
 * so a ticket the viewer cannot open is neither listed nor counted; the empty state is the same
 * whether there are none or none visible (no count is shown).
 */
export function ProjectTickets({ projectId }: { projectId: string }) {
  const t = useT();
  const locale = useCurrentLocale();
  const api = useHelpdeskApi();
  const { workspaceId } = useSessionState();
  const tickets = useInfiniteQuery({
    queryKey: ["helpdesk", "tickets", workspaceId, "project", projectId],
    enabled: workspaceId !== null,
    initialPageParam: "",
    queryFn: ({ pageParam }) =>
      api.listTickets({ project_id: projectId, cursor: pageParam || undefined, limit: 20 }),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
  const items = tickets.data?.pages.flatMap((page) => page.items) ?? [];

  if (tickets.isPending) return <ListLoading />;
  if (tickets.isError) return <AccountLoadError message={t("project.tickets.loadError")} onRetry={() => void tickets.refetch()} />;
  if (items.length === 0) return <EmptyState icon={LifeBuoy} title={t("project.tickets.empty")} description={t("project.tickets.note")} />;

  return (
    <div className="grid gap-2">
      <DataList aria-label={t("project.tab.tickets")}>
        {items.map((ticket: Ticket) => (
          <DataRow key={ticket.id} interactive>
            <div className="grid min-w-0 gap-0.5">
              <Link to={`/helpdesk/${ticket.id}`} className={cn("font-medium break-words", stretchedLink)}>
                {ticket.key} · {ticket.title}
              </Link>
              <p className="m-0 text-xs text-muted-foreground">
                {formatDateTime(ticket.created_at, locale)}
              </p>
            </div>
            <Badge variant={statusTones[ticket.status].badge} className={cn("shrink-0", statusTones[ticket.status].text)}>
              {t(statusKeys[ticket.status])}
            </Badge>
          </DataRow>
        ))}
      </DataList>
      <p className="m-0 text-xs text-muted-foreground">{t("project.tickets.note")}</p>
      {tickets.hasNextPage && <LoadMore loading={tickets.isFetchingNextPage} onClick={() => void tickets.fetchNextPage()} />}
      <Button asChild variant="link" className="w-fit px-0">
        <Link to="/helpdesk">{t("project.tickets.openHelpdesk")}</Link>
      </Button>
    </div>
  );
}
