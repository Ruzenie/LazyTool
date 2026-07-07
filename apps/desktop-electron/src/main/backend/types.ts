// Electron main 内部使用的后端传输类型。

export type BackendEndpoint =
  | { mode: "tcp"; host: string; port: number; token: string }
  | { mode: "socket"; socketPath: string; token: string };

export type ErrorEnvelope = {
  error: {
    code: string;
    message: string;
    details: Record<string, unknown>;
  };
  trace_id: string;
};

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
}
