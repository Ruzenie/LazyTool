// Renderer 可见 API 契约，所有实现都留在 preload/main 边界内。

import type {
  HealthViewContract,
  KernelEventContract,
  KernelStatusContract,
} from "../shared/ipc";

export type LazyToolAPI = {
  system: {
    health(): Promise<HealthViewContract>;
    kernelStatus(): Promise<KernelStatusContract>;
    onKernelEvent(listener: (event: KernelEventContract) => void): () => void;
  };
};
