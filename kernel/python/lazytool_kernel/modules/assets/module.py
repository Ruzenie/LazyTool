from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="assets", dependencies=("kernel.storage", "kernel.events"))
