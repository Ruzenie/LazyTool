import { z } from "zod";

export const IPC_CHANNELS = {
  systemHealth: "lazytool:system:health",
  kernelStatus: "lazytool:kernel:status",
  eventsSubscribe: "lazytool:events:subscribe",
  eventsUnsubscribe: "lazytool:events:unsubscribe",
  eventsPush: "lazytool:events:push",
} as const;

export const healthViewSchema = z
  .object({
    status: z.literal("ok"),
    kernelVersion: z.string().min(1),
  })
  .strict();

export const kernelStatusSchema = z
  .object({
    status: z.enum(["idle", "starting", "ready", "failed", "stopping", "stopped"]),
  })
  .strict();

export const kernelEventSchema = z
  .object({
    event_id: z.string().min(1),
    run_id: z.string().nullable(),
    type: z.string().min(1),
    payload: z.record(z.string(), z.unknown()),
    created_at: z.string().min(1),
  })
  .strict();

export type HealthViewContract = z.infer<typeof healthViewSchema>;
export type KernelStatusContract = z.infer<typeof kernelStatusSchema>;
export type KernelEventContract = z.infer<typeof kernelEventSchema>;
