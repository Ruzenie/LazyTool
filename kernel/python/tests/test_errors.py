import asyncio

import httpx

from lazytool_kernel.app import create_app
from lazytool_kernel.config import KernelSettings
from lazytool_kernel.modules.base import KernelContext


class ErrorRoutesModule:
    id = "test.errors"
    version = "0.1.0"
    dependencies: tuple[str, ...] = ()

    def register_api(self, router: object) -> None:
        @router.get("/validation")  # type: ignore[attr-defined]
        async def validation(count: int) -> dict[str, int]:
            return {"count": count}

        @router.get("/explode")  # type: ignore[attr-defined]
        async def explode() -> None:
            raise RuntimeError("secret internal failure")

    def register_events(self, event_bus: object) -> None:
        return None

    def register_tools(self, tool_registry: object) -> None:
        return None

    def on_startup(self, context: KernelContext) -> None:
        return None

    def on_shutdown(self, context: KernelContext) -> None:
        return None


def settings() -> KernelSettings:
    return KernelSettings(
        auth_token="secret-token",
        listen_mode="tcp",
        host="127.0.0.1",
        port=0,
    )


def get(path: str) -> httpx.Response:
    async def request() -> httpx.Response:
        app = create_app(settings(), modules=[ErrorRoutesModule()])
        transport = httpx.ASGITransport(app=app, raise_app_exceptions=False)
        async with httpx.AsyncClient(transport=transport, base_url="http://testserver") as client:
            return await client.get(
                path,
                headers={"Authorization": "Bearer secret-token"},
            )

    return asyncio.run(request())


def assert_error_envelope(response: httpx.Response, code: str) -> None:
    payload = response.json()
    assert payload["error"]["code"] == code
    assert isinstance(payload["error"]["message"], str)
    assert isinstance(payload["error"]["details"], dict)
    assert payload["trace_id"].startswith("trace_")


def test_validation_errors_use_error_envelope() -> None:
    response = get("/api/validation?count=not-an-int")

    assert response.status_code == 422
    assert_error_envelope(response, "request.invalid")


def test_not_found_uses_error_envelope() -> None:
    response = get("/missing")

    assert response.status_code == 404
    assert_error_envelope(response, "request.not_found")


def test_unhandled_errors_hide_internal_message() -> None:
    response = get("/api/explode")

    assert response.status_code == 500
    assert_error_envelope(response, "kernel.internal")
    assert "secret internal failure" not in response.text
