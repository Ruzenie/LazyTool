// Renderer 安全门面：把后端 payload 转成 UI 可用的数据形态。

export type HealthView = {
  status: "ok";
  kernelVersion: string;
};

type HealthResponse = {
  status: "ok";
  kernel_version: string;
};

export type BackendJsonClient = {
  getJson<T = unknown>(path: string): Promise<T>;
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
}
