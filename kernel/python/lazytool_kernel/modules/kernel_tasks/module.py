"""长任务状态管理模块占位入口。"""

from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="kernel.tasks", dependencies=("kernel.events", "kernel.storage"))
