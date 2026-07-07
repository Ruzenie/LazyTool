from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="rag", dependencies=("kernel.storage", "kernel.tasks", "providers"))
