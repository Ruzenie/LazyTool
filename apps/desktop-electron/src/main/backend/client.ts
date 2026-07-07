// 通过私有 IPC 或开发 TCP 调用 Python 内核的 HTTP/JSON 客户端。

import http from "node:http";

import { BackendEndpoint, BackendError, ErrorEnvelope } from "./types";

export type RawBackendResponse = { statusCode: number; body: string };
export type BackendRequester = (options: http.RequestOptions, body?: string) => Promise<RawBackendResponse>;

export class BackendClient {
  constructor(
    private readonly endpoint: BackendEndpoint,
    private readonly requester: BackendRequester = defaultRequester,
  ) {}

  async getJson<T = unknown>(path: string): Promise<T> {
    return this.requestJson<T>("GET", path);
  }

  async requestJson<T = unknown>(
    method: "GET" | "POST" | "PUT" | "PATCH" | "DELETE",
    path: string,
    body?: unknown,
  ): Promise<T> {
    const raw = body === undefined ? undefined : JSON.stringify(body);
    const response = await this.requester(this.requestOptions(method, path, raw), raw);
    const text = response.body.trim();
    const parsed = text.length > 0 ? JSON.parse(text) : {};
    if (response.statusCode < 200 || response.statusCode >= 300) {
      throw new BackendError(parsed as ErrorEnvelope);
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

function defaultRequester(options: http.RequestOptions, body?: string): Promise<RawBackendResponse> {
  return new Promise((resolve, reject) => {
    const request = http.request(options, (response) => {
      const chunks: Buffer[] = [];
      response.on("data", (chunk: Buffer) => chunks.push(chunk));
      response.on("end", () => {
        resolve({
          statusCode: response.statusCode ?? 0,
          body: Buffer.concat(chunks).toString("utf8"),
        });
      });
    });
    request.on("error", reject);
    if (body !== undefined) request.write(body);
    request.end();
  });
}
