// Electron 应用级生命周期：Kernel/IPC 单例，窗口可重复创建。

export type DesktopAppControllerOptions = {
  runtime: {
    start(): Promise<void>;
    stop(): Promise<void>;
  };
  registerHandlers(): void;
  hasUsableWindow(): boolean;
  createWindow(): Promise<void>;
};

export class DesktopAppController {
  private startPromise: Promise<void> | undefined;
  private shutdownPromise: Promise<void> | undefined;

  constructor(private readonly options: DesktopAppControllerOptions) {}

  start(): Promise<void> {
    if (!this.startPromise) this.startPromise = this.performStart();
    return this.startPromise;
  }

  async activate(): Promise<void> {
    await this.start();
    if (!this.options.hasUsableWindow()) await this.options.createWindow();
  }

  shutdown(): Promise<void> {
    if (!this.shutdownPromise) this.shutdownPromise = this.options.runtime.stop();
    return this.shutdownPromise;
  }

  private async performStart(): Promise<void> {
    try {
      await this.options.runtime.start();
      this.options.registerHandlers();
      if (!this.options.hasUsableWindow()) await this.options.createWindow();
    } catch (error) {
      await this.options.runtime.stop();
      throw error;
    }
  }
}
