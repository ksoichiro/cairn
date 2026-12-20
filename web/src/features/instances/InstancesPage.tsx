import { useMemo, useState } from "react";
import { useInstances, useOperate } from "../../api/queries.ts";
import type { Instance, Operation } from "../../api/types.ts";
import { lastLaunchLabel, loaderLabel } from "../../lib/format.ts";
import {
  compareVersions,
  defaultSort,
  emptyFilter,
  filterAndSort,
  type Filter,
  type Sort,
  type SortKey,
} from "./query.ts";

const columns: { key: SortKey; label: string; numeric?: boolean }[] = [
  { key: "name", label: "Name" },
  { key: "group", label: "Group" },
  { key: "mc", label: "MC" },
  { key: "loader", label: "Loader" },
  { key: "mods", label: "Mods", numeric: true },
  { key: "lastLaunch", label: "Last launch" },
  { key: "running", label: "State" },
];

function uniqueSorted(values: string[], cmp?: (a: string, b: string) => number): string[] {
  return [...new Set(values.filter((v) => v !== ""))].sort(cmp);
}

export function InstancesPage() {
  const instances = useInstances();
  const operate = useOperate();
  const [filter, setFilter] = useState<Filter>(emptyFilter);
  const [sort, setSort] = useState<Sort>(defaultSort);

  const all = useMemo(() => instances.data ?? [], [instances.data]);
  const rows = useMemo(() => filterAndSort(all, filter, sort), [all, filter, sort]);
  const groups = useMemo(() => uniqueSorted(all.map((i) => i.group ?? "")), [all]);
  const loaders = useMemo(() => uniqueSorted(all.map((i) => i.loader || "vanilla")), [all]);
  const mcVersions = useMemo(
    () =>
      uniqueSorted(
        all.map((i) => i.minecraftVersion ?? ""),
        (a, b) => compareVersions(b, a),
      ),
    [all],
  );
  const runningCount = all.filter((i) => i.running).length;

  const update = (patch: Partial<Filter>) => setFilter((prev) => ({ ...prev, ...patch }));
  const toggleSort = (key: SortKey) =>
    setSort((prev) => ({ key, reverse: prev.key === key ? !prev.reverse : false }));
  const run = (inst: Instance, op: Operation) => operate.mutate({ id: inst.id, op });
  const pendingID = operate.isPending ? operate.variables?.id : undefined;

  return (
    <div className="page">
      <header className="toolbar">
        <h1>cairn</h1>
        <input
          type="search"
          placeholder="Filter by name or ID"
          aria-label="Filter by name or ID"
          value={filter.text}
          onChange={(e) => update({ text: e.target.value })}
          autoFocus
        />
        <select
          aria-label="Loader"
          value={filter.loader}
          onChange={(e) => update({ loader: e.target.value })}
        >
          <option value="">All loaders</option>
          {loaders.map((l) => (
            <option key={l} value={l}>
              {l}
            </option>
          ))}
        </select>
        <input
          aria-label="Minecraft version"
          placeholder="MC (e.g. 1.20)"
          list="mc-versions"
          value={filter.mc}
          onChange={(e) => update({ mc: e.target.value.trim() })}
          className="mc"
        />
        <datalist id="mc-versions">
          {mcVersions.map((v) => (
            <option key={v} value={v} />
          ))}
        </datalist>
        <select
          aria-label="Group"
          value={filter.group}
          onChange={(e) => update({ group: e.target.value })}
        >
          <option value="">All groups</option>
          {groups.map((g) => (
            <option key={g} value={g}>
              {g}
            </option>
          ))}
        </select>
        <label className="check">
          <input
            type="checkbox"
            checked={filter.runningOnly}
            onChange={(e) => update({ runningOnly: e.target.checked })}
          />
          Running only
        </label>
        <button type="button" onClick={() => setFilter(emptyFilter)}>
          Clear
        </button>
        <span className="count" aria-live="polite">
          {rows.length} / {all.length} instances, {runningCount} running
        </span>
      </header>

      {instances.isError && (
        <p role="alert" className="error">
          Could not load instances: {instances.error.message}
        </p>
      )}
      {operate.isError && (
        <p role="alert" className="error">
          Could not {operate.variables?.op} {operate.variables?.id}: {operate.error.message}
        </p>
      )}

      {instances.isPending ? (
        <p className="muted">Loading…</p>
      ) : (
        <table>
          <thead>
            <tr>
              {columns.map((c) => {
                const active = sort.key === c.key;
                return (
                  <th
                    key={c.key}
                    className={c.numeric ? "num" : undefined}
                    aria-sort={active ? (sort.reverse ? "ascending" : "descending") : undefined}
                  >
                    <button type="button" onClick={() => toggleSort(c.key)}>
                      {c.label}
                      {active ? (sort.reverse ? " ▲" : " ▼") : ""}
                    </button>
                  </th>
                );
              })}
              <th>
                <span className="visually-hidden">Actions</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.map((inst) => (
              <tr key={inst.id} className={inst.running ? "running" : undefined}>
                <td title={inst.id === inst.name ? inst.dir : `${inst.id}\n${inst.dir}`}>
                  {inst.name}
                  {inst.problems && inst.problems.length > 0 && (
                    <span
                      className="warn"
                      title={`Could not read:\n${inst.problems.join("\n")}`}
                      aria-label="Some files could not be read"
                    >
                      {" "}
                      ⚠
                    </span>
                  )}
                </td>
                <td>{inst.group ?? "-"}</td>
                <td>{inst.minecraftVersion ?? "-"}</td>
                <td>{loaderLabel(inst)}</td>
                <td className="num">{inst.modCount}</td>
                <td>{lastLaunchLabel(inst.lastLaunch)}</td>
                <td>{inst.running ? "Running" : ""}</td>
                <td className="actions">
                  {inst.running ? (
                    <button
                      type="button"
                      disabled={pendingID === inst.id}
                      onClick={() => run(inst, "stop")}
                      aria-label={`Stop ${inst.name}`}
                    >
                      Stop
                    </button>
                  ) : (
                    <button
                      type="button"
                      disabled={pendingID === inst.id}
                      onClick={() => run(inst, "launch")}
                      aria-label={`Launch ${inst.name}`}
                    >
                      Launch
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {!instances.isPending && rows.length === 0 && all.length > 0 && (
        <p className="muted">No instances match the filter.</p>
      )}
    </div>
  );
}
