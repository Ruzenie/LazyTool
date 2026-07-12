"""跨平台 Kernel sidecar 的命令行和监听器入口。"""

from __future__ import annotations

import argparse
import asyncio
import json
import os
import signal
import socket
import uuid
from collections.abc import Callable, Iterator
from contextlib import contextmanager
from dataclasses import dataclass
from pathlib import Path

import uvicorn

from . import KERNEL_PROTOCOL_VERSION, KERNEL_VERSION
from .app import create_app
from .config import KernelSettings
from .contracts import KernelReadyInfo


class KernelUvicornServer(uvicorn.Server):
    @contextmanager
    def capture_signals(self) -> Iterator[None]:
        """Kernel owns signal handling so cleanup always reaches the outer finally."""

        yield


@dataclass(frozen=True)
class ServerOptions:
    listen_mode: str
    auth_token: str
    host: str = "127.0.0.1"
    port: int = 0
    socket_path: str = ""
    ready_file: str = ""

    def __post_init__(self) -> None:
        self.settings()
        if not self.ready_file.strip():
            raise ValueError("ready_file is required")

    def settings(self) -> KernelSettings:
        return KernelSettings(
            auth_token=self.auth_token,
            listen_mode=self.listen_mode,
            host=self.host,
            port=self.port,
            socket_path=self.socket_path,
            ready_file=self.ready_file,
        )


def build_uvicorn_config(
    options: ServerOptions,
    shutdown_request: Callable[[], None] | None = None,
) -> uvicorn.Config:
    settings = options.settings()
    app = create_app(settings, shutdown_request=shutdown_request)
    if settings.listen_mode == "unix":
        return uvicorn.Config(app=app, uds=settings.socket_path, log_level="info")
    return uvicorn.Config(
        app=app,
        host=settings.host,
        port=settings.port,
        log_level="info",
    )


def create_listener(settings: KernelSettings) -> tuple[socket.socket, KernelReadyInfo]:
    if settings.listen_mode == "unix":
        socket_path = Path(settings.socket_path)
        socket_path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
        os.chmod(socket_path.parent, 0o700)
        remove_runtime_file(socket_path)
        listener = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        listener.bind(str(socket_path))
        os.chmod(socket_path, 0o600)
        ready = KernelReadyInfo(
            protocol_version=KERNEL_PROTOCOL_VERSION,
            kernel_version=KERNEL_VERSION,
            pid=os.getpid(),
            transport="unix",
            socket_path=str(socket_path),
        )
    else:
        listener = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        listener.bind((settings.host, settings.port))
        host, port = listener.getsockname()[:2]
        ready = KernelReadyInfo(
            protocol_version=KERNEL_PROTOCOL_VERSION,
            kernel_version=KERNEL_VERSION,
            pid=os.getpid(),
            transport="tcp",
            host=str(host),
            port=int(port),
        )
    listener.listen(128)
    listener.setblocking(False)
    return listener, ready


def atomic_write_ready_file(path: str | Path, ready: KernelReadyInfo) -> None:
    destination = Path(path)
    destination.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    os.chmod(destination.parent, 0o700)
    temporary = destination.with_name(f".{destination.name}.{uuid.uuid4().hex}.tmp")
    try:
        with temporary.open("x", encoding="utf-8") as handle:
            os.chmod(temporary, 0o600)
            json.dump(ready.model_dump(mode="json"), handle, sort_keys=True)
            handle.write("\n")
            handle.flush()
            os.fsync(handle.fileno())
        os.replace(temporary, destination)
        os.chmod(destination, 0o600)
    finally:
        remove_runtime_file(temporary)


def remove_runtime_file(path: str | Path) -> None:
    try:
        Path(path).unlink()
    except FileNotFoundError:
        return


def parse_args(argv: list[str] | None = None) -> ServerOptions:
    parser = argparse.ArgumentParser(prog="lazytool-kernel")
    parser.add_argument("--listen", choices=["unix", "tcp"], default="tcp")
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=0)
    parser.add_argument("--socket", default="")
    parser.add_argument("--ready-file", required=True)
    args = parser.parse_args(argv)
    token = os.environ.get("LAZYTOOL_INTERNAL_TOKEN", "").strip()
    return ServerOptions(
        listen_mode=args.listen,
        auth_token=token,
        host=args.host,
        port=args.port,
        socket_path=args.socket,
        ready_file=args.ready_file,
    )


async def serve(options: ServerOptions) -> None:
    settings = options.settings()
    listener, ready = create_listener(settings)
    server_holder: dict[str, KernelUvicornServer] = {}

    def request_shutdown() -> None:
        server_holder["server"].should_exit = True

    server = KernelUvicornServer(build_uvicorn_config(options, request_shutdown))
    server_holder["server"] = server
    restore_signals = install_shutdown_handlers(server)
    atomic_write_ready_file(settings.ready_file, ready)
    try:
        await server.serve(sockets=[listener])
    finally:
        restore_signals()
        listener.close()
        remove_runtime_file(settings.ready_file)
        if settings.listen_mode == "unix":
            remove_runtime_file(settings.socket_path)


def install_shutdown_handlers(server: uvicorn.Server) -> Callable[[], None]:
    previous: dict[signal.Signals, object] = {}

    def request_shutdown(signum: int, _frame: object) -> None:
        if signum == signal.SIGINT and server.should_exit:
            server.force_exit = True
        server.should_exit = True

    for signum in (signal.SIGINT, signal.SIGTERM):
        previous[signum] = signal.getsignal(signum)
        signal.signal(signum, request_shutdown)

    def restore() -> None:
        for signum, handler in previous.items():
            signal.signal(signum, handler)  # type: ignore[arg-type]

    return restore


def main(argv: list[str] | None = None) -> None:
    asyncio.run(serve(parse_args(argv)))
