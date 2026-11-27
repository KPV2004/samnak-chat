import type { Project } from "@samnak/core";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { FormError } from "../components/FormError";
import { useT } from "../i18n/useT";
import { errorKey } from "../lib/errors";
import { useProjectApi } from "./api";

/** Confirms archiving a project from its card or its page; the same copy in both places (PRJ-02). */
export function ArchiveProjectDialog({
  project,
  open,
  onOpenChange,
}: {
  project: Project | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const t = useT();
  const api = useProjectApi();
  const queryClient = useQueryClient();
  const archive = useMutation({
    mutationFn: (id: string) => api.archiveProject(id),
    onSuccess: () => {
      toast.success(t("project.archivedDone"));
      onOpenChange(false);
      return Promise.all([
        queryClient.invalidateQueries({ queryKey: ["projects"] }),
        queryClient.invalidateQueries({ queryKey: ["project"] }),
        queryClient.invalidateQueries({ queryKey: ["project-cards"] }),
      ]);
    },
  });

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t("project.archiveTitle", { name: project?.name ?? "" })}</DialogTitle>
          <DialogDescription>{t("project.archiveBody")}</DialogDescription>
        </DialogHeader>
        {archive.isError && (
          <FormError
            message={t(
              errorKey(archive.error, {
                403: "project.archiveForbidden",
                404: "project.gone",
              }),
            )}
          />
        )}
        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t("cancel")}
          </Button>
          <Button
            type="button"
            disabled={archive.isPending || !project}
            onClick={() => project && archive.mutate(project.id)}
          >
            {t("project.archive")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
