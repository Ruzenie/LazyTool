"""Python 内核运行时配置。"""

from __future__ import annotations

from dataclasses import dataclass


@dataclass(frozen=True)
class KernelSettings:
    auth_token: str
    listen_mode: str
    host: str = "127.0.0.1"
    port: int = 0
    socket_path: str = ""
    ready_file: str = ""

    def __post_init__(self) -> None:
        if not self.auth_token.strip():
            raise ValueError("auth_token is required")
        if self.listen_mode not in {"unix", "tcp"}:
            raise ValueError(f"unsupported listen_mode: {self.listen_mode}")
        if self.listen_mode == "unix" and not self.socket_path.strip():
            raise ValueError("socket_path is required for unix mode")
        if self.listen_mode == "tcp" and self.host not in {"127.0.0.1", "localhost", "::1"}:
            raise ValueError("tcp mode must bind to loopback only")
