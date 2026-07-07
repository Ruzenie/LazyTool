// Renderer 可见 API 契约，所有实现都留在 preload/main 边界内。

export type LazyToolAPI = {
  system: {
    health(): Promise<{ status: "ok"; kernelVersion: string }>;
  };
};
