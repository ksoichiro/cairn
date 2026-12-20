import { describe, expect, it } from "vitest";
import type { Instance } from "../../api/types.ts";
import { compareVersions, emptyFilter, filterAndSort, matches, sortInstances } from "./query.ts";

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

const list = [
  inst({ id: "a", name: "Alpha", minecraftVersion: "1.20.1", loader: "fabric", group: "Dev" }),
  inst({ id: "b", name: "beta", minecraftVersion: "1.21", lastLaunch: "2026-01-02T00:00:00Z" }),
  inst({
    id: "c",
    name: "Gamma",
    minecraftVersion: "1.20",
    loader: "neoforge",
    running: true,
    modCount: 30,
    lastLaunch: "2026-03-01T00:00:00Z",
  }),
];

const ids = (l: Instance[]) => l.map((i) => i.id);

describe("matches", () => {
  it("matches name or ID case-insensitively", () => {
    expect(ids(list.filter((i) => matches(i, { ...emptyFilter, text: "ALP" })))).toEqual(["a"]);
    expect(ids(list.filter((i) => matches(i, { ...emptyFilter, text: "c" })))).toEqual(["c"]);
  });

  it("treats a missing loader as vanilla", () => {
    expect(ids(list.filter((i) => matches(i, { ...emptyFilter, loader: "vanilla" })))).toEqual([
      "b",
    ]);
  });

  it("matches patch releases of an MC version", () => {
    expect(ids(list.filter((i) => matches(i, { ...emptyFilter, mc: "1.20" })))).toEqual(["a", "c"]);
    expect(ids(list.filter((i) => matches(i, { ...emptyFilter, mc: "1.2" })))).toEqual([]);
  });

  it("filters by group and running state", () => {
    expect(ids(list.filter((i) => matches(i, { ...emptyFilter, group: "Dev" })))).toEqual(["a"]);
    expect(ids(list.filter((i) => matches(i, { ...emptyFilter, runningOnly: true })))).toEqual([
      "c",
    ]);
  });
});

describe("sortInstances", () => {
  it("puts the most recently launched first and never-launched last", () => {
    expect(ids(sortInstances(list, { key: "lastLaunch", reverse: false }))).toEqual([
      "c",
      "b",
      "a",
    ]);
  });

  it("sorts by name case-insensitively and reverses", () => {
    expect(ids(sortInstances(list, { key: "name", reverse: false }))).toEqual(["a", "b", "c"]);
    expect(ids(sortInstances(list, { key: "name", reverse: true }))).toEqual(["c", "b", "a"]);
  });

  it("puts the newest MC version first", () => {
    expect(ids(sortInstances(list, { key: "mc", reverse: false }))).toEqual(["b", "a", "c"]);
  });

  it("puts ungrouped instances after grouped ones", () => {
    expect(ids(sortInstances(list, { key: "group", reverse: false }))).toEqual(["a", "b", "c"]);
  });

  it("does not modify the input", () => {
    const copy = [...list];
    sortInstances(list, { key: "mods", reverse: false });
    expect(list).toEqual(copy);
  });
});

describe("compareVersions", () => {
  it("compares numerically per segment", () => {
    expect(compareVersions("1.20.10", "1.20.9")).toBeGreaterThan(0);
    expect(compareVersions("1.20", "1.20.1")).toBeLessThan(0);
    expect(compareVersions("", "1.0")).toBeLessThan(0);
    expect(compareVersions("1.21", "1.21")).toBe(0);
  });
});

describe("filterAndSort", () => {
  it("filters then sorts", () => {
    expect(
      ids(filterAndSort(list, { ...emptyFilter, mc: "1.20" }, { key: "mods", reverse: false })),
    ).toEqual(["c", "a"]);
  });
});
