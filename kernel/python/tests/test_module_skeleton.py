from lazytool_kernel.modules import builtin_modules
from lazytool_kernel.modules.base import KernelContext, KernelModule


def test_builtin_modules_match_foundation_spec() -> None:
    module_ids = [module.id for module in builtin_modules()]
    assert module_ids == [
        "kernel.config",
        "kernel.auth",
        "kernel.events",
        "kernel.tasks",
        "kernel.storage",
        "providers",
        "rag",
        "agent",
        "tools",
        "workflow",
        "assets",
        "settings",
    ]


def test_builtin_modules_expose_lifecycle_interface() -> None:
    context = KernelContext()
    for module in builtin_modules():
        assert isinstance(module, KernelModule)
        module.register_api(None)
        module.register_events(None)
        module.register_tools(None)
        module.on_startup(context)
        module.on_shutdown(context)
