"""跨进程 API 使用的稳定数据契约。"""

from __future__ import annotations

import uuid
import json
from datetime import UTC, datetime
from typing import Literal

from pydantic import BaseModel, ConfigDict, Field, field_serializer, model_validator


def _prefixed_id(prefix: str) -> str:
    return f"{prefix}_{uuid.uuid4().hex}"


class StrictContract(BaseModel):
    model_config = ConfigDict(
        extra="forbid",
        json_schema_serialization_defaults_required=True,
    )


class HealthResponse(StrictContract):
    status: Literal["ok"] = "ok"
    kernel_version: str


class ShutdownResponse(StrictContract):
    status: Literal["stopping"] = "stopping"


class EventEnvelope(StrictContract):
    event_id: str = Field(default_factory=lambda: _prefixed_id("evt"))
    run_id: str | None = None
    type: str
    payload: dict[str, object]
    created_at: datetime = Field(default_factory=lambda: datetime.now(UTC))

    @field_serializer("created_at")
    def serialize_created_at(self, value: datetime) -> str:
        return value.astimezone(UTC).isoformat().replace("+00:00", "Z")

    def as_dict(self) -> dict[str, object]:
        return self.model_dump(mode="json")

    def to_ndjson(self) -> str:
        return json.dumps(
            self.model_dump(mode="json"),
            separators=(",", ":"),
            ensure_ascii=False,
        ) + "\n"


class ErrorBody(StrictContract):
    code: str
    message: str
    details: dict[str, object] = Field(default_factory=dict)


class ErrorEnvelope(StrictContract):
    error: ErrorBody
    trace_id: str = Field(default_factory=lambda: _prefixed_id("trace"))

    @classmethod
    def create(
        cls,
        code: str,
        message: str,
        details: dict[str, object] | None = None,
    ) -> ErrorEnvelope:
        return cls(
            error=ErrorBody(
                code=code,
                message=message,
                details=details or {},
            )
        )


class KernelReadyInfo(StrictContract):
    protocol_version: str
    kernel_version: str
    pid: int
    transport: Literal["unix", "tcp"]
    socket_path: str | None = None
    host: str | None = None
    port: int | None = None

    @model_validator(mode="after")
    def validate_endpoint(self) -> KernelReadyInfo:
        if self.transport == "unix":
            if not self.socket_path or self.host is not None or self.port is not None:
                raise ValueError("unix transport requires only socket_path")
        elif (
            self.socket_path is not None
            or self.host not in {"127.0.0.1", "localhost", "::1"}
            or self.port is None
            or not 0 < self.port <= 65535
        ):
            raise ValueError("tcp transport requires only a loopback host and port")
        return self
