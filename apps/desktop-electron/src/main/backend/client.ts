// 有超时、取消和响应上限的 Kernel HTTP/JSON 客户端。

import http from "node:http";

import { BackendEndpoint, BackendError, isErrorEnvelope } from "./types";

export type RawBackendResponse = {
  statusCode: number;
  chunks: AsyncIterable<Buffer>;
};

export type BackendRequest = {
  body: string | undefined;
  signal: AbortSignal;
};

export type BackendRequester = (
  options: http.RequestOptions,
  request: BackendRequest,
) => Promise<RawBackendResponse>;

export type BackendClientOptions = {
  requester?: BackendRequester;
  timeoutMs?: number;
  maxResponseBytes?: number;
};

export type BackendCallOptions = {
  signal?: AbortSignal;
};

export class BackendClient {
  private readonly requester: BackendRequester;
  private readonly timeoutMs: number;
  private readonly maxResponseBytes: number;

  constructor(
    private readonly endpoint: BackendEndpoint,
    options: BackendClientOptions = {},
  ) {
    this.requester = options.requester ?? defaultRequester;
    this.timeoutMs = options.timeoutMs ?? 5_000;
    this.maxResponseBytes = options.maxResponseBytes ?? 1024 * 1024;
  }

  async getJson<T = unknown>(path: string, options: BackendCallOptions = {}): Promise<T> {
    return this.requestJson<T>("GET", path, undefined, options);
  }

  async requestJson<T = unknown>(
    method: "GET" | "POST" | "PUT" | "PATCH" | "DELETE",
    path: string,
    body?: unknown,
    options: BackendCallOptions = {},
  ): Promise<T> {
    if (options.signal?.aborted) {
      throw BackendError.local("backend.cancelled", "Backend request was cancelled");
    }

    const rawBody = body === undefined ? undefined : JSON.stringify(body);
    const controller = new AbortController();
    let timedOut = false;
    const cancelFromCaller = () => controller.abort();
    options.signal?.addEventListener("abort", cancelFromCaller, { once: true });
    const timeout = setTimeout(() => {
      timedOut = true;
      controller.abort();
    }, this.timeoutMs);

    const aborted = new Promise<never>((_resolve, reject) => {
      controller.signal.addEventListener(
        "abort",
        () => {
          reject(
            timedOut
              ? BackendError.local("backend.timeout", "Backend request timed out", {
                  timeout_ms: this.timeoutMs,
                })
              : BackendError.local("backend.cancelled", "Backend request was cancelled"),
          );
        },
        { once: true },
      );
    });

    try {
      const operation = this.performRequest<T>(method, path, rawBody, controller.signal);
      return await Promise.race([operation, aborted]);
    } catch (error) {
      if (error instanceof BackendError) throw error;
      throw BackendError.local("backend.unavailable", "Kernel backend is unavailable", {
        cause: error instanceof Error ? error.message : String(error),
      });
    } finally {
      clearTimeout(timeout);
      options.signal?.removeEventListener("abort", cancelFromCaller);
    }
  }

  private async performRequest<T>(
    method: string,
    path: string,
    body: string | undefined,
    signal: AbortSignal,
  ): Promise<T> {
    const response = await this.requester(this.requestOptions(method, path, body), {
      body,
      signal,
    });
    const chunks: Buffer[] = [];
    let size = 0;
    for await (const chunk of response.chunks) {
      size += chunk.byteLength;
      if (size > this.maxResponseBytes) {
        throw BackendError.local(
          "backend.response_too_large",
          "Kernel response exceeded the byte limit",
          { max_response_bytes: this.maxResponseBytes },
        );
      }
      chunks.push(chunk);
    }

    const text = Buffer.concat(chunks).toString("utf8").trim();
    let parsed: unknown = {};
    if (text.length > 0) {
      try {
        parsed = JSON.parse(text);
      } catch {
        throw BackendError.local("backend.invalid_json", "Kernel returned invalid JSON");
      }
    }
    if (response.statusCode < 200 || response.statusCode >= 300) {
      if (isErrorEnvelope(parsed)) throw new BackendError(parsed);
      throw BackendError.local("backend.http_error", "Kernel returned an invalid error response", {
        status_code: response.statusCode,
      });
    }
    return parsed as T;
  }

  private requestOptions(method: string, path: string, body?: string): http.RequestOptions {
    const headers: Record<string, string> = {
      Authorization: `Bearer ${this.endpoint.token}`,
      Accept: "application/json",
    };
    if (body !== undefined) {
      headers["Content-Type"] = "application/json";
      headers["Content-Length"] = Buffer.byteLength(body).toString();
    }

    return this.endpoint.mode === "socket"
      ? { socketPath: this.endpoint.socketPath, path, method, headers }
      : { hostname: this.endpoint.host, port: this.endpoint.port, path, method, headers };
  }
}

async function defaultRequester(
  options: http.RequestOptions,
  backendRequest: BackendRequest,
): Promise<RawBackendResponse> {
  return new Promise((resolve, reject) => {
    let responseStream: http.IncomingMessage | undefined;
    const request = http.request(options, (response) => {
      responseStream = response;
      response.once("close", () => backendRequest.signal.removeEventListener("abort", abort));
      resolve({
        statusCode: response.statusCode ?? 0,
        chunks: response,
      });
    });
    const abort = () => {
      const error = new Error("request aborted");
      request.destroy(error);
      responseStream?.destroy(error);
    };
    backendRequest.signal.addEventListener("abort", abort, { once: true });
    request.on("error", (error) => {
      backendRequest.signal.removeEventListener("abort", abort);
      reject(error);
    });
    if (backendRequest.body !== undefined) request.write(backendRequest.body);
    request.end();
  });
}
