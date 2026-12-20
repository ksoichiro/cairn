import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Instance } from "../../api/types.ts";
import { InstancesPage } from "./InstancesPage.tsx";

function inst(p: Partial<Instance> & { id: string }): Instance {
  return {
    name: p.id,
    dir: `/i/${p.id}`,
    running: false,
    totalPlayed: 0,
    modCount: 0,
    disabledModCount: 0,
    ...p,
  };
}

let instances: Instance[];
let fetchMock: ReturnType<typeof vi.fn>;

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

beforeEach(() => {
  instances = [
    inst({
      id: "dev",
      name: "Dev World",
      minecraftVersion: "1.21.1",
      loader: "neoforge",
      loaderVersion: "21.1.1",
      group: "Mods",
      modCount: 12,
      lastLaunch: "2026-03-01T00:00:00Z",
    }),
    inst({ id: "plain", name: "Plain", minecraftVersion: "1.20.1", running: true }),
  ];
  fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
    if (url === "api/instances") {
      return json(instances);
    }
    if (url === "api/instances/plain/stop" && init?.method === "POST") {
      return json({ error: `instance "plain" is not running` }, 409);
    }
    if (init?.method === "POST") {
      return new Response(null, { status: 204 });
    }
    return json({ error: "not found" }, 404);
  });
  vi.stubGlobal("fetch", fetchMock);
});

function renderPage() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <InstancesPage />
    </QueryClientProvider>,
  );
}

function bodyRows(): HTMLElement[] {
  const [, body] = screen.getAllByRole("rowgroup");
  return within(body!).getAllByRole("row");
}

describe("InstancesPage", () => {
  it("lists instances with their columns, newest launch first", async () => {
    renderPage();
    expect(await screen.findByText("Dev World")).toBeInTheDocument();
    const rows = bodyRows();
    expect(rows).toHaveLength(2);
    expect(within(rows[0]!).getByText("neoforge 21.1.1")).toBeInTheDocument();
    expect(within(rows[0]!).getByText("Mods")).toBeInTheDocument();
    expect(within(rows[0]!).getByText("12")).toBeInTheDocument();
    expect(within(rows[1]!).getByText("vanilla")).toBeInTheDocument();
    expect(within(rows[1]!).getByText("Running")).toBeInTheDocument();
    expect(screen.getByText("2 / 2 instances, 1 running")).toBeInTheDocument();
  });

  it("filters by text and loader", async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByText("Dev World");

    await user.type(screen.getByLabelText("Filter by name or ID"), "pla");
    expect(bodyRows()).toHaveLength(1);
    expect(screen.getByText("Plain")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Clear" }));
    await user.selectOptions(screen.getByLabelText("Loader"), "neoforge");
    expect(bodyRows()).toHaveLength(1);
    expect(screen.getByText("Dev World")).toBeInTheDocument();
  });

  it("sorts by a column and reverses on a second click", async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByText("Dev World");

    await user.click(screen.getByRole("button", { name: "Name" }));
    expect(within(bodyRows()[0]!).getByText("Dev World")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Name/ }));
    expect(within(bodyRows()[0]!).getByText("Plain")).toBeInTheDocument();
  });

  it("launches an instance with a JSON POST", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(await screen.findByRole("button", { name: "Launch Dev World" }));
    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(
        "api/instances/dev/launch",
        expect.objectContaining({
          method: "POST",
          headers: { "Content-Type": "application/json" },
        }),
      ),
    );
  });

  it("shows the server's error when an operation fails", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(await screen.findByRole("button", { name: "Stop Plain" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      `Could not stop plain: instance "plain" is not running`,
    );
  });

  it("shows an error when the list cannot be loaded", async () => {
    fetchMock.mockImplementation(async () => json({ error: "read instances folder: boom" }, 500));
    renderPage();
    expect(await screen.findByRole("alert")).toHaveTextContent("read instances folder: boom");
  });
});
