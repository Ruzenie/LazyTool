"""内置内核模块注册表。"""

from __future__ import annotations

from .agent import create_module as create_agent_module
from .assets import create_module as create_assets_module
from .kernel_auth import create_module as create_kernel_auth_module
from .kernel_config import create_module as create_kernel_config_module
from .kernel_events import create_module as create_kernel_events_module
from .kernel_storage import create_module as create_kernel_storage_module
from .kernel_tasks import create_module as create_kernel_tasks_module
from .providers import create_module as create_providers_module
from .rag import create_module as create_rag_module
from .settings import create_module as create_settings_module
from .tools import create_module as create_tools_module
from .workflow import create_module as create_workflow_module
from .base import KernelModule


def builtin_modules() -> list[KernelModule]:
    return [
        create_kernel_config_module(),
        create_kernel_auth_module(),
        create_kernel_events_module(),
        create_kernel_tasks_module(),
        create_kernel_storage_module(),
        create_providers_module(),
        create_rag_module(),
        create_agent_module(),
        create_tools_module(),
        create_workflow_module(),
        create_assets_module(),
        create_settings_module(),
    ]
