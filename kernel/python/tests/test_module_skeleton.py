import asyncio

from lazytool_kernel.modules import builtin_modules
from lazytool_kernel.modules.base import KernelContext, KernelModule
from lazytool_kernel.app import create_app
from lazytool_kernel.config import KernelSettings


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


def test_create_app_wires_module_registration_and_lifecycle() -> None:
    class RecordingModule:
        id = "recording"
        version = "0.1.0"
        dependencies: tuple[str, ...] = ()

        def __init__(self) -> None:
            self.calls: list[str] = []

        def register_api(self, router: object) -> None:
            self.calls.append("register_api")

        def register_events(self, event_bus: object) -> None:
            self.calls.append("register_events")

        def register_tools(self, tool_registry: object) -> None:
            self.calls.append("register_tools")

        def on_startup(self, context: KernelContext) -> None:
            self.calls.append("on_startup")

        def on_shutdown(self, context: KernelContext) -> None:
            self.calls.append("on_shutdown")

    module = RecordingModule()
    settings = KernelSettings(auth_token="secret-token", listen_mode="tcp", host="127.0.0.1", port=0)
    app = create_app(settings, modules=[module])

    assert app.state.kernel_modules == [module]
    assert module.calls == ["register_api", "register_events", "register_tools"]

    async def run_lifespan() -> None:
        async with app.router.lifespan_context(app):
            assert module.calls[-1] == "on_startup"

    asyncio.run(run_lifespan())
    assert module.calls[-1] == "on_shutdown"
