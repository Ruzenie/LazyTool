"""Electron 到 Python 内核调用的内部鉴权和统一错误响应。"""

from __future__ import annotations

import secrets
from typing import Annotated

from fastapi import Depends, FastAPI, Request, Security
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse
from fastapi.security import HTTPAuthorizationCredentials, HTTPBearer
from starlette.exceptions import HTTPException as StarletteHTTPException

from .config import KernelSettings
from .contracts import ErrorEnvelope


_INTERNAL_BEARER = HTTPBearer(
    auto_error=False,
    scheme_name="InternalBearerAuth",
    description="Ephemeral bearer token shared only with the Electron main process.",
)


def error_envelope(code: str, message: str, details: dict[str, object] | None = None) -> dict[str, object]:
    """兼容旧调用点的字典形式错误信封。"""

    return ErrorEnvelope.create(code, message, details).model_dump(mode="json")


class KernelError(Exception):
    def __init__(self, status_code: int, envelope: ErrorEnvelope) -> None:
        self.status_code = status_code
        self.envelope = envelope


class InternalAuthError(KernelError):
    def __init__(self, envelope: ErrorEnvelope | dict[str, object]) -> None:
        parsed = envelope if isinstance(envelope, ErrorEnvelope) else ErrorEnvelope.model_validate(envelope)
        super().__init__(401, parsed)


async def internal_auth_exception_handler(_request: Request, exc: InternalAuthError) -> JSONResponse:
    return _error_response(exc.status_code, exc.envelope)


async def kernel_error_exception_handler(_request: Request, exc: KernelError) -> JSONResponse:
    return _error_response(exc.status_code, exc.envelope)


async def validation_exception_handler(_request: Request, exc: RequestValidationError) -> JSONResponse:
    envelope = ErrorEnvelope.create(
        "request.invalid",
        "Request validation failed",
        {"errors": exc.errors()},
    )
    return _error_response(422, envelope)


async def http_exception_handler(_request: Request, exc: StarletteHTTPException) -> JSONResponse:
    code = "request.not_found" if exc.status_code == 404 else "request.http_error"
    message = "Resource not found" if exc.status_code == 404 else str(exc.detail)
    return _error_response(exc.status_code, ErrorEnvelope.create(code, message))


async def unhandled_exception_handler(_request: Request, _exc: Exception) -> JSONResponse:
    return _error_response(
        500,
        ErrorEnvelope.create("kernel.internal", "Internal Kernel error"),
    )


def install_error_handlers(app: FastAPI) -> None:
    app.add_exception_handler(InternalAuthError, internal_auth_exception_handler)
    app.add_exception_handler(KernelError, kernel_error_exception_handler)
    app.add_exception_handler(RequestValidationError, validation_exception_handler)
    app.add_exception_handler(StarletteHTTPException, http_exception_handler)
    app.add_exception_handler(Exception, unhandled_exception_handler)


def _error_response(status_code: int, envelope: ErrorEnvelope) -> JSONResponse:
    return JSONResponse(status_code=status_code, content=envelope.model_dump(mode="json"))


class InternalAuth:
    def __init__(self, settings: KernelSettings) -> None:
        self._token = settings.auth_token
        self.dependency = Depends(self.require_bearer)

    async def require_bearer(
        self,
        credentials: Annotated[
            HTTPAuthorizationCredentials | None,
            Security(_INTERNAL_BEARER),
        ],
    ) -> None:
        valid = (
            credentials is not None
            and credentials.scheme.lower() == "bearer"
            and secrets.compare_digest(credentials.credentials, self._token)
        )
        if not valid:
            raise InternalAuthError(
                ErrorEnvelope.create(
                    "auth.invalid_token",
                    "Missing or invalid internal auth token",
                )
            )
