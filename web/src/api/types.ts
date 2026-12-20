// Mirrors prism.Instance as encoded by GET /api/instances.
export type Loader = "" | "fabric" | "forge" | "neoforge" | "quilt" | "liteloader";

export interface Instance {
  id: string;
  name: string;
  group?: string;
  dir: string;
  gameDir?: string;
  minecraftVersion?: string;
  loader?: Loader;
  loaderVersion?: string;
  running: boolean;
  lastLaunch?: string;
  // Nanoseconds (Go time.Duration).
  totalPlayed: number;
  modCount: number;
  disabledModCount: number;
  problems?: string[];
}

export type Operation = "launch" | "stop";
