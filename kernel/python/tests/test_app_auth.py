import asyncio

import httpx
import pytest
from fastapi import FastAPI

from lazytool_kernel.auth import InternalAuth, InternalAuthError, internal_auth_exception_handler
from lazytool_kernel.config import KernelSettings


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
