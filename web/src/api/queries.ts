import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { fetchInstances, operate } from "./client.ts";
import type { Operation } from "./types.ts";

const instancesKey = ["instances"] as const;

// Polling keeps the Running column current when a game is started or closed
// outside cairn.
const pollMs = 5000;

export function useInstances() {
  return useQuery({ queryKey: instancesKey, queryFn: fetchInstances, refetchInterval: pollMs });
}

export function useOperate() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ id, op }: { id: string; op: Operation }) => operate(id, op),
    onSettled: () => client.invalidateQueries({ queryKey: instancesKey }),
  });
}
