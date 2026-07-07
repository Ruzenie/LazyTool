from lazytool_kernel.modules.base import NoopKernelModule


def create_module() -> NoopKernelModule:
    return NoopKernelModule(id="workflow", dependencies=("kernel.tasks", "tools", "agent"))
