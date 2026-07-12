// Electron main 内部使用的后端传输和稳定错误类型。

import type { components } from "../../shared/contracts.generated";

export type BackendEndpoint =
  | { mode: "tcp"; host: string; port: number; token: string }
  | { mode: "socket"; socketPath: string; token: string };

export type ErrorEnvelope = components["schemas"]["ErrorEnvelope"];

export class BackendError extends Error {
  readonly code: string;
  readonly details: Record<string, unknown>;
  readonly traceId: string;

  constructor(envelope: ErrorEnvelope) {
    super(envelope.error.message);
    this.name = "BackendError";
    this.code = envelope.error.code;
    this.details = envelope.error.details;
    this.traceId = envelope.trace_id;
  }

  static local(code: string, message: string, details: Record<string, unknown> = {}): BackendError {
    return new BackendError({
      error: { code, message, details },
      trace_id: `trace_local_${crypto.randomUUID().replaceAll("-", "")}`,
    });
  }
}

export function isErrorEnvelope(value: unknown): value is ErrorEnvelope {
  if (!isRecord(value) || !isRecord(value.error)) return false;
  return (
    typeof value.trace_id === "string" &&
    typeof value.error.code === "string" &&
    typeof value.error.message === "string" &&
    isRecord(value.error.details)
  );
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}
