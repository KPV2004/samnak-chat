export type ProjectStatusKey = "active" | "in_progress" | "completed";

export const projectStatuses = ["active", "in_progress", "completed"] as const satisfies readonly ProjectStatusKey[];

export const projectStatusKey: Record<ProjectStatusKey, "project.status.active" | "project.status.in_progress" | "project.status.completed"> = {
  active: "project.status.active",
  in_progress: "project.status.in_progress",
  completed: "project.status.completed",
};

export const projectStatusTones: Record<ProjectStatusKey, string> = {
  active: "border-success/40 text-success",
  in_progress: "border-warning/50 text-warning",
  completed: "border-border text-muted-foreground",
};

export function asProjectStatus(value: string): ProjectStatusKey {
  return projectStatuses.find((status) => status === value) ?? "active";
}
