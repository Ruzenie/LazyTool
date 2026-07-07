"""数据库和文件持久化模块占位入口。"""

from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="kernel.storage", dependencies=("kernel.config",))
