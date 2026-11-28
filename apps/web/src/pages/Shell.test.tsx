import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { chatRoutes, renderApp } from "../test-utils";

/**
 * The shell owns one scroll pane. It must be a positioned ancestor (sr-only labels are absolute,
 * and an unpositioned one stretches the document), and the root clips the oversized height.
 */
describe("shell layout", () => {
  it("keeps one positioned, scrollable pane and clips the root", async () => {
    renderApp({ route: "/", routes: chatRoutes });

    const main = await screen.findByRole("main");
    const pane = main.parentElement!;
    expect(pane.className).toContain("relative");
    expect(pane.className).toContain("overflow-y-auto");
    expect(pane.className).toContain("flex-1");

    const root = pane.parentElement!.parentElement!;
    expect(root.className).toContain("h-dvh");
    expect(root.className).toContain("overflow-hidden");
  });
});
