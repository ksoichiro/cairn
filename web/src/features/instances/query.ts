import type { Instance } from "../../api/types.ts";
import { loaderLabel } from "../../lib/format.ts";

export interface Filter {
  // Matches name or ID, case-insensitive.
  text: string;
  // "" for any loader, "vanilla" for no loader.
  loader: string;
  // "1.20" matches 1.20 and 1.20.x, like `cairn list --mc`.
  mc: string;
  // "" for any group.
  group: string;
  runningOnly: boolean;
}

export const emptyFilter: Filter = { text: "", loader: "", mc: "", group: "", runningOnly: false };

export function matches(inst: Instance, f: Filter): boolean {
  if (f.text) {
    const q = f.text.toLowerCase();
    if (!inst.name.toLowerCase().includes(q) && !inst.id.toLowerCase().includes(q)) {
      return false;
    }
  }
  if (f.loader && (inst.loader || "vanilla") !== f.loader) {
    return false;
  }
  if (f.mc) {
    const v = inst.minecraftVersion ?? "";
    if (v !== f.mc && !v.startsWith(`${f.mc}.`)) {
      return false;
    }
  }
  if (f.group && (inst.group ?? "") !== f.group) {
    return false;
  }
  if (f.runningOnly && !inst.running) {
    return false;
  }
  return true;
}

export type SortKey = "name" | "group" | "mc" | "loader" | "mods" | "lastLaunch" | "running";

export interface Sort {
  key: SortKey;
  // Each key has a natural direction (newest, most, running first);
  // reverse flips it.
  reverse: boolean;
}

export const defaultSort: Sort = { key: "lastLaunch", reverse: false };

// Same rules as the core's compareVersions: numeric segments compare as
// numbers and rank above text; an empty version is the lowest.
export function compareVersions(a: string, b: string): number {
  if (a === b) return 0;
  if (a === "") return -1;
  if (b === "") return 1;
  const as = a.split(/[.\-+ ]/);
  const bs = b.split(/[.\-+ ]/);
  for (let i = 0; i < Math.max(as.length, bs.length); i++) {
    const x = as[i];
    const y = bs[i];
    if (x === undefined) return -1;
    if (y === undefined) return 1;
    const xn = /^\d+$/.test(x);
    const yn = /^\d+$/.test(y);
    if (xn && yn) {
      const d = Number(x) - Number(y);
      if (d !== 0) return d < 0 ? -1 : 1;
    } else if (xn !== yn) {
      return xn ? 1 : -1;
    } else if (x !== y) {
      return x < y ? -1 : 1;
    }
  }
  return 0;
}

function byName(a: Instance, b: Instance): number {
  const c = a.name.toLowerCase().localeCompare(b.name.toLowerCase());
  return c !== 0 ? c : a.id.localeCompare(b.id);
}

function time(iso: string | undefined): number {
  return iso ? new Date(iso).getTime() : 0;
}

const compare: Record<SortKey, (a: Instance, b: Instance) => number> = {
  name: () => 0,
  group: (a, b) => {
    // Ungrouped instances go last.
    const x = a.group ?? "";
    const y = b.group ?? "";
    if (x === y) return 0;
    if (!x) return 1;
    if (!y) return -1;
    return x.toLowerCase().localeCompare(y.toLowerCase());
  },
  mc: (a, b) => compareVersions(b.minecraftVersion ?? "", a.minecraftVersion ?? ""),
  loader: (a, b) => loaderLabel(a).localeCompare(loaderLabel(b)),
  mods: (a, b) => b.modCount - a.modCount,
  lastLaunch: (a, b) => time(b.lastLaunch) - time(a.lastLaunch),
  running: (a, b) => Number(b.running) - Number(a.running),
};

export function sortInstances(list: Instance[], sort: Sort): Instance[] {
  const cmp = compare[sort.key];
  const sign = sort.reverse ? -1 : 1;
  return [...list].sort((a, b) => sign * (cmp(a, b) || byName(a, b)));
}

export function filterAndSort(list: Instance[], f: Filter, sort: Sort): Instance[] {
  return sortInstances(
    list.filter((inst) => matches(inst, f)),
    sort,
  );
}
