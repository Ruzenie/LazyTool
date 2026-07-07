"""用户可编辑配置 API 模块占位入口。"""

from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="settings", dependencies=("kernel.config", "providers"))
