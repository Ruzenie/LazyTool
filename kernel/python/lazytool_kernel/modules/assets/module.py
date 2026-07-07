"""生成产物和索引产物模块占位入口。"""

from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="assets", dependencies=("kernel.storage", "kernel.events"))
