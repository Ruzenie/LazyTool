from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="providers", dependencies=("kernel.config", "kernel.events"))
