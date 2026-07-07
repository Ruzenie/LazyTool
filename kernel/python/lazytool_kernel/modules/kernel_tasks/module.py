from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="kernel.tasks", dependencies=("kernel.events", "kernel.storage"))
