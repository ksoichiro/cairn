import type { Instance } from "../api/types.ts";

export function loaderLabel(inst: Instance): string {
  if (!inst.loader) {
    return "vanilla";
  }
  return inst.loaderVersion ? `${inst.loader} ${inst.loaderVersion}` : inst.loader;
}

function pad(n: number): string {
  return String(n).padStart(2, "0");
}

export function lastLaunchLabel(iso: string | undefined): string {
  if (!iso) {
    return "-";
  }
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) {
    return "-";
  }
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}
