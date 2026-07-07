from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="agent", dependencies=("kernel.tasks", "rag", "tools", "providers"))
