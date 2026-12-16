import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, test, vi } from "vitest";
import results from "../../../eval/results.json";
import { App } from "../App";
import { json } from "../test/data";

test("the page shows measured numbers, the tie and the losses", async () => {
  history.replaceState(null, "", "/quality");
  vi.stubGlobal("fetch", async () => json({ mode: "hybrid", results: [] }));
  render(<App />);
  expect(screen.getByRole("heading", { level: 1 }).textContent).toMatch(/ties with keyword/i);
  const average = (name: string) => results.methods.find((m) => m.method === name)!.ndcg10.average.toFixed(2);
  const overall = screen.getByRole("list", { name: "All questions" });
  expect(within(overall).getByText("Combined").closest("li")!.textContent).toContain(average("hybrid"));
  expect(within(overall).getByText("Keyword").closest("li")!.textContent).toContain(average("keyword"));

  const losses = screen.getByRole("table", { name: /combined search loses/i });
  expect(within(losses).getAllByRole("row")).toHaveLength(results.losses.length + 1);
  await userEvent.click(within(losses).getByRole("link", { name: results.losses[0]!.text }));
  expect(new URLSearchParams(location.search).get("q")).toBe(results.losses[0]!.text);
});
