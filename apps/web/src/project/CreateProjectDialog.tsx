import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { MoreOptions } from "../components/MoreOptions";
import { FormError } from "../components/FormError";
import { Field } from "../components/Field";
import { useT } from "../i18n/useT";
import { errorKey } from "../lib/errors";
import { useProjectApi } from "./api";

const maxName = 100;
const maxDescription = 4000;

/** Creates a workspace project. The server opens the board with its default columns. */
export function CreateProjectDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const t = useT();
  const api = useProjectApi();
  const queryClient = useQueryClient();
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [due, setDue] = useState("");
  const [nameMissing, setNameMissing] = useState(false);

  const create = useMutation({
    mutationFn: () =>
      api.createProject({
        name: name.trim(),
        description: description.trim(),
        ...(due ? { due_at: new Date(`${due}T00:00:00Z`).toISOString() } : {}),
      }),
    onSuccess: () => {
      toast.success(t("project.created"));
      close();
      return queryClient.invalidateQueries({ queryKey: ["projects"] });
    },
  });

  function close() {
    onOpenChange(false);
    setName("");
    setDescription("");
    setDue("");
    setNameMissing(false);
    create.reset();
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    const clean = name.trim();
    setNameMissing(clean === "");
    if (clean === "") return ((e.currentTarget as HTMLFormElement).elements.namedItem("name") as HTMLElement).focus();
    create.mutate();
  }

  return (
    <Dialog open={open} onOpenChange={(next) => (next ? onOpenChange(true) : close())}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t("project.new")}</DialogTitle>
          <DialogDescription>{t("project.newHint")}</DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} noValidate className="grid gap-4">
          <Field label={t("project.name")} error={nameMissing ? t("project.nameRequired") : undefined}>
            {({ id, describedBy, invalid }) => (
              <Input
                id={id}
                name="name"
                value={name}
                maxLength={maxName}
                aria-invalid={invalid || undefined}
                aria-describedby={describedBy}
                onChange={(e) => setName(e.target.value)}
              />
            )}
          </Field>
          <MoreOptions>
            <Field label={t("project.description")}>
              {({ id }) => (
                <textarea
                  id={id}
                  rows={3}
                  value={description}
                  maxLength={maxDescription}
                  onChange={(e) => setDescription(e.target.value)}
                  className="min-h-20 w-full rounded-md border border-input bg-transparent px-3 py-2 text-sm outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
                />
              )}
            </Field>
            <Field label={t("project.due")}>
              {({ id }) => <Input id={id} type="date" value={due} onChange={(e) => setDue(e.target.value)} />}
            </Field>
          </MoreOptions>
          <FormError message={create.isError ? t(errorKey(create.error)) : null} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={close}>
              {t("cancel")}
            </Button>
            <Button type="submit" disabled={create.isPending}>
              {t("project.create")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
