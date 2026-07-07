"""Electron 到 Python 内核调用的内部 token 鉴权。"""

from __future__ import annotations

import secrets
import uuid

from fastapi import Depends, Header, Request
from fastapi.responses import JSONResponse

from .config import KernelSettings


def error_envelope(code: str, message: str, details: dict[str, object] | None = None) -> dict[str, object]:
    return {
        "error": {
            "code": code,
            "message": message,
            "details": details or {},
        },
        "trace_id": f"trace_{uuid.uuid4().hex}",
    }


class InternalAuthError(Exception):
    def __init__(self, envelope: dict[str, object]) -> None:
        self.envelope = envelope


async def internal_auth_exception_handler(_request: Request, exc: InternalAuthError) -> JSONResponse:
    return JSONResponse(status_code=401, content=exc.envelope)


class InternalAuth:
    def __init__(self, settings: KernelSettings) -> None:
        self._token = settings.auth_token
        self.dependency = Depends(self.require_bearer)

    async def require_bearer(self, authorization: str | None = Header(default=None)) -> None:
        expected = f"Bearer {self._token}"
        if authorization is None or not secrets.compare_digest(authorization, expected):
            raise InternalAuthError(
                error_envelope(
                    "auth.invalid_token",
                    "Missing or invalid internal auth token",
                )
            )
