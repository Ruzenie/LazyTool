"""运行时间线和系统事件模块占位入口。"""

from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="kernel.events", dependencies=("kernel.config",))
