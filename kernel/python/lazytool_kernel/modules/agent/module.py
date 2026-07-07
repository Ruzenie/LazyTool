"""意图路由和运行编排模块占位入口。"""

from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="agent", dependencies=("kernel.tasks", "rag", "tools", "providers"))
