// Renderer 安全门面：把后端 payload 转成 UI 可用的数据形态。

import type { components } from "../../shared/contracts.generated";

export type HealthView = {
  status: "ok";
  kernelVersion: string;
};

type HealthResponse = components["schemas"]["HealthResponse"];

export type BackendJsonClient = {
  getJson<T = unknown>(path: string): Promise<T>;
  requestJson<T = unknown>(method: "POST", path: string): Promise<T>;
};

export class BackendFacade {
  constructor(private readonly client: BackendJsonClient) {}

  async health(): Promise<HealthView> {
    const response = await this.client.getJson<HealthResponse>("/api/health");
    return {
      status: response.status,
      kernelVersion: response.kernel_version,
    };
  }

  async shutdown(): Promise<{ status: "stopping" }> {
    return this.client.requestJson<{ status: "stopping" }>("POST", "/api/system/shutdown");
  }
}
