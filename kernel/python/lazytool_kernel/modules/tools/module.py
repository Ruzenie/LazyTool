"""工具预览、执行和审计模块占位入口。"""

from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="tools", dependencies=("kernel.events", "kernel.storage"))
