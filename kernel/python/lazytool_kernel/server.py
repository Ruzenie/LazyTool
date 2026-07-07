"""IPC 和开发 TCP 监听器的命令行入口。"""

from __future__ import annotations

import argparse
import os
from dataclasses import dataclass

import uvicorn

from .app import create_app
from .config import KernelSettings


@dataclass(frozen=True)
class ServerOptions:
    listen_mode: str
    auth_token: str
    host: str = "127.0.0.1"
    port: int = 0
    socket_path: str = ""

    def __post_init__(self) -> None:
        self.settings()

    def settings(self) -> KernelSettings:
        return KernelSettings(
            auth_token=self.auth_token,
            listen_mode=self.listen_mode,
            host=self.host,
            port=self.port,
            socket_path=self.socket_path,
        )


def build_uvicorn_config(options: ServerOptions) -> uvicorn.Config:
    settings = options.settings()
    app = create_app(settings)
    if settings.listen_mode in {"ipc", "unix"}:
        return uvicorn.Config(app=app, uds=settings.socket_path, log_level="info")
    return uvicorn.Config(app=app, host=settings.host, port=settings.port, log_level="info")


def parse_args(argv: list[str] | None = None) -> ServerOptions:
    parser = argparse.ArgumentParser(prog="lazytool-kernel")
    parser.add_argument("--listen", choices=["ipc", "unix", "tcp"], default="tcp")
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=0)
    parser.add_argument("--socket", default="")
    args = parser.parse_args(argv)
    token = os.environ.get("LAZYTOOL_INTERNAL_TOKEN", "").strip()
    return ServerOptions(
        listen_mode=args.listen,
        auth_token=token,
        host=args.host,
        port=args.port,
        socket_path=args.socket,
    )


def main(argv: list[str] | None = None) -> None:
    config = build_uvicorn_config(parse_args(argv))
    server = uvicorn.Server(config)
    server.run()
