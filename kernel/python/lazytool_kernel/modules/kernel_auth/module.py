"""内部安全鉴权模块占位入口。"""

from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="kernel.auth", dependencies=("kernel.config",))
