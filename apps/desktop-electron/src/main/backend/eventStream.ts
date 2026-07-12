// 增量解析、可取消和可续传的 Kernel NDJSON 事件客户端。

import http from "node:http";
import { StringDecoder } from "node:string_decoder";

import { BackendEndpoint, BackendError } from "./types";
import type { operations } from "../../shared/contracts.generated";

export type KernelEvent = operations["events_api_events_get"]["responses"][200]["content"]["application/x-ndjson"];

export type EventStreamResponse = {
  statusCode: number;
  chunks: AsyncIterable<Buffer>;
};

export type EventStreamRequester = (
  options: http.RequestOptions,
  signal: AbortSignal,
) => Promise<EventStreamResponse>;

export type EventStreamClientOptions = {
  requester?: EventStreamRequester;
  maxLineBytes?: number;
  reconnectAttempts?: number;
  reconnectBaseMs?: number;
};

export type EventStreamCallOptions = {
  afterEventId?: string;
  signal?: AbortSignal;
};

export class EventStreamClient {
  private readonly requester: EventStreamRequester;
  private readonly maxLineBytes: number;
  private readonly reconnectAttempts: number;
  private readonly reconnectBaseMs: number;

  constructor(
    private readonly endpoint: BackendEndpoint,
    options: EventStreamClientOptions = {},
  ) {
    this.requester = options.requester ?? defaultEventRequester;
    this.maxLineBytes = options.maxLineBytes ?? 256 * 1024;
    this.reconnectAttempts = options.reconnectAttempts ?? 5;
    this.reconnectBaseMs = options.reconnectBaseMs ?? 100;
  }

  async streamOnce(
    onEvent: (event: KernelEvent) => void,
    options: EventStreamCallOptions = {},
  ): Promise<string | undefined> {
    if (options.signal?.aborted) return options.afterEventId;
    const signal = options.signal ?? new AbortController().signal;
    const response = await this.requester(this.requestOptions(options.afterEventId), signal);
    if (response.statusCode < 200 || response.statusCode >= 300) {
      throw BackendError.local("backend.stream_http_error", "Kernel event stream was rejected", {
        status_code: response.statusCode,
      });
    }

    const decoder = new StringDecoder("utf8");
    let pending = "";
    let lastEventId = options.afterEventId;
    for await (const chunk of response.chunks) {
      if (signal.aborted) return lastEventId;
      pending += decoder.write(chunk);
      this.assertLineSize(pending);
      let newline = pending.indexOf("\n");
      while (newline >= 0) {
        const line = pending.slice(0, newline).trimEnd();
        pending = pending.slice(newline + 1);
        if (line.length > 0) {
          const event = this.parseEvent(line);
          lastEventId = event.event_id;
          onEvent(event);
        }
        this.assertLineSize(pending);
        newline = pending.indexOf("\n");
      }
    }
    pending += decoder.end();
    if (pending.trim().length > 0) {
      this.assertLineSize(pending);
      const event = this.parseEvent(pending.trimEnd());
      lastEventId = event.event_id;
      onEvent(event);
    }
    return lastEventId;
  }

  async subscribe(
    onEvent: (event: KernelEvent) => void,
    options: EventStreamCallOptions = {},
  ): Promise<void> {
    let lastEventId = options.afterEventId;
    for (let attempt = 0; !options.signal?.aborted; attempt += 1) {
      try {
        lastEventId = await this.streamOnce(onEvent, {
          ...(lastEventId === undefined ? {} : { afterEventId: lastEventId }),
          ...(options.signal === undefined ? {} : { signal: options.signal }),
        });
      } catch (error) {
        if (options.signal?.aborted) return;
        if (attempt >= this.reconnectAttempts) throw error;
      }
      if (options.signal?.aborted) return;
      if (attempt >= this.reconnectAttempts) {
        throw BackendError.local("backend.stream_ended", "Kernel event stream ended unexpectedly");
      }
      await abortableDelay(this.reconnectBaseMs * 2 ** attempt, options.signal);
    }
  }

  private requestOptions(afterEventId?: string): http.RequestOptions {
    const path =
      afterEventId === undefined
        ? "/api/events"
        : `/api/events?after_event_id=${encodeURIComponent(afterEventId)}`;
    const headers = {
      Authorization: `Bearer ${this.endpoint.token}`,
      Accept: "application/x-ndjson",
    };
    return this.endpoint.mode === "socket"
      ? { socketPath: this.endpoint.socketPath, path, method: "GET", headers }
      : { hostname: this.endpoint.host, port: this.endpoint.port, path, method: "GET", headers };
  }

  private assertLineSize(line: string): void {
    if (Buffer.byteLength(line) > this.maxLineBytes) {
      throw BackendError.local(
        "backend.stream_line_too_large",
        "Kernel event exceeded the line byte limit",
        { max_line_bytes: this.maxLineBytes },
      );
    }
  }

  private parseEvent(line: string): KernelEvent {
    try {
      const value: unknown = JSON.parse(line);
      if (!isKernelEvent(value)) throw new Error("invalid event shape");
      return value;
    } catch {
      throw BackendError.local("backend.stream_invalid_event", "Kernel returned an invalid event");
    }
  }
}

function isKernelEvent(value: unknown): value is KernelEvent {
  if (!isRecord(value) || !isRecord(value.payload)) return false;
  return (
    typeof value.event_id === "string" &&
    (typeof value.run_id === "string" || value.run_id === null) &&
    typeof value.type === "string" &&
    typeof value.created_at === "string"
  );
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function abortableDelay(ms: number, signal?: AbortSignal): Promise<void> {
  if (ms <= 0 || signal?.aborted) return Promise.resolve();
  return new Promise((resolve) => {
    const timeout = setTimeout(resolve, ms);
    signal?.addEventListener(
      "abort",
      () => {
        clearTimeout(timeout);
        resolve();
      },
      { once: true },
    );
  });
}

async function defaultEventRequester(
  options: http.RequestOptions,
  signal: AbortSignal,
): Promise<EventStreamResponse> {
  return new Promise((resolve, reject) => {
    let responseStream: http.IncomingMessage | undefined;
    const request = http.request(options, (response) => {
      responseStream = response;
      response.once("close", () => signal.removeEventListener("abort", abort));
      resolve({ statusCode: response.statusCode ?? 0, chunks: response });
    });
    const abort = () => {
      const error = new Error("event stream aborted");
      request.destroy(error);
      responseStream?.destroy(error);
    };
    signal.addEventListener("abort", abort, { once: true });
    request.on("error", (error) => {
      signal.removeEventListener("abort", abort);
      reject(error);
    });
    request.end();
  });
}
