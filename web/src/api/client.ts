import type { Instance, Operation } from "./types.ts";

export class ApiError extends Error {}

async function check(res: Response): Promise<Response> {
  if (res.ok) {
    return res;
  }
  let message = `${res.status} ${res.statusText}`;
  try {
    const body = (await res.json()) as { error?: string };
    if (body.error) {
      message = body.error;
    }
  } catch {
    // Not JSON; keep the status line.
  }
  throw new ApiError(message);
}

export async function fetchInstances(): Promise<Instance[]> {
  const res = await check(await fetch("api/instances"));
  return (await res.json()) as Instance[];
}

export async function operate(id: string, op: Operation): Promise<void> {
  // The server only accepts writes with a JSON content type (cross-site
  // request guard), so the header is required even without a body.
  await check(
    await fetch(`api/instances/${encodeURIComponent(id)}/${op}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: "{}",
    }),
  );
}
