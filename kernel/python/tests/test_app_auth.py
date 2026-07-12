import asyncio

import httpx
import pytest
from fastapi import FastAPI

from lazytool_kernel.auth import InternalAuth, InternalAuthError, internal_auth_exception_handler
from lazytool_kernel.config import KernelSettings
from lazytool_kernel.modules.base import NoopKernelModule


def build_test_app(token: str) -> FastAPI:
    settings = KernelSettings(auth_token=token, listen_mode="tcp", host="127.0.0.1", port=0)
    auth = InternalAuth(settings)
    app = FastAPI()
    app.add_exception_handler(InternalAuthError, internal_auth_exception_handler)

    @app.get("/protected", dependencies=[auth.dependency])
    def protected() -> dict[str, str]:
        return {"status": "ok"}

    return app


def get(app: FastAPI, path: str, headers: dict[str, str] | None = None) -> httpx.Response:
    async def request() -> httpx.Response:
        transport = httpx.ASGITransport(app=app)
        async with httpx.AsyncClient(transport=transport, base_url="http://testserver") as client:
            return await client.get(path, headers=headers)

    return asyncio.run(request())


def post(app: FastAPI, path: str, headers: dict[str, str] | None = None) -> httpx.Response:
    async def request() -> httpx.Response:
        transport = httpx.ASGITransport(app=app)
        async with httpx.AsyncClient(transport=transport, base_url="http://testserver") as client:
            return await client.post(path, headers=headers)

    return asyncio.run(request())


def test_protected_route_accepts_valid_bearer_token() -> None:
    response = get(build_test_app("secret-token"), "/protected", headers={"Authorization": "Bearer secret-token"})
    assert response.status_code == 200
    assert response.json() == {"status": "ok"}


@pytest.mark.parametrize(
    "header",
    [
        None,
        "",
        "Bearer wrong-token",
        "Basic secret-token",
    ],
)
def test_protected_route_rejects_missing_or_invalid_token(header: str | None) -> None:
    app = build_test_app("secret-token")
    headers = {}
    if header is not None:
        headers["Authorization"] = header
    response = get(app, "/protected", headers=headers)
    assert response.status_code == 401
    body = response.json()
    assert body["error"]["code"] == "auth.invalid_token"
    assert body["error"]["message"] == "Missing or invalid internal auth token"
    assert isinstance(body["trace_id"], str)


def test_settings_require_token() -> None:
    with pytest.raises(ValueError, match="auth_token is required"):
        KernelSettings(auth_token="", listen_mode="tcp", host="127.0.0.1", port=0)


def test_module_routes_cannot_bypass_internal_auth() -> None:
    from lazytool_kernel.app import create_app

    class SecretModule(NoopKernelModule):
        def register_api(self, router: object) -> None:
            @router.get("/module-secret")  # type: ignore[attr-defined]
            async def module_secret() -> dict[str, bool]:
                return {"secret": True}

    app = create_app(
        KernelSettings(
            auth_token="secret-token",
            listen_mode="tcp",
            host="127.0.0.1",
            port=0,
        ),
        modules=[SecretModule(id="secret")],
    )

    rejected = get(app, "/api/module-secret")
    accepted = get(
        app,
        "/api/module-secret",
        headers={"Authorization": "Bearer secret-token"},
    )

    assert rejected.status_code == 401
    assert rejected.json()["error"]["code"] == "auth.invalid_token"
    assert accepted.status_code == 200
    assert accepted.json() == {"secret": True}


def test_authenticated_shutdown_requests_graceful_server_exit() -> None:
    from lazytool_kernel.app import create_app

    calls: list[str] = []
    app = create_app(
        KernelSettings(
            auth_token="secret-token",
            listen_mode="tcp",
            host="127.0.0.1",
            port=0,
        ),
        modules=[],
        shutdown_request=lambda: calls.append("shutdown"),
    )

    rejected = post(app, "/api/system/shutdown")
    accepted = post(
        app,
        "/api/system/shutdown",
        headers={"Authorization": "Bearer secret-token"},
    )

    assert rejected.status_code == 401
    assert accepted.status_code == 202
    assert accepted.json() == {"status": "stopping"}
    assert calls == ["shutdown"]
