"""RAG 的导入、检索和证据链路模块占位入口。"""

from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="rag", dependencies=("kernel.storage", "kernel.tasks", "providers"))
