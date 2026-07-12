import crypto from "node:crypto";

export class KernelRuntimeError extends Error {
  readonly traceId: string;

  constructor(
    readonly code: string,
    message: string,
    readonly details: Record<string, unknown> = {},
    options?: ErrorOptions,
  ) {
    super(message, options);
    this.name = "KernelRuntimeError";
    this.traceId = `trace_local_${crypto.randomUUID().replaceAll("-", "")}`;
  }
}
