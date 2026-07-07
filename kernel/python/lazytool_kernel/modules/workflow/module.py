"""未来图式流程执行模块占位入口。"""

from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="workflow", dependencies=("kernel.tasks", "tools", "agent"))
