import json
import os
import shutil
import socket
import tempfile
import sys
from pathlib import Path

import pytest

from lazytool_kernel.contracts import KernelReadyInfo
from lazytool_kernel.server import (
    ServerOptions,
    atomic_write_ready_file,
    create_listener,
    remove_runtime_file,
)


def test_ready_info_requires_exactly_one_transport_endpoint() -> None:
    with pytest.raises(ValueError):
        KernelReadyInfo(
            transport="unix",
            pid=1,
            kernel_version="0.1.0",
            protocol_version="1",
        )

    with pytest.raises(ValueError):
        KernelReadyInfo(
            transport="tcp",
            host="127.0.0.1",
            port=1234,
            socket_path="/tmp/not-allowed.sock",
            pid=1,
            kernel_version="0.1.0",
            protocol_version="1",
        )


def test_atomic_ready_file_contains_valid_private_json(tmp_path: Path) -> None:
    path = tmp_path / "runtime" / "ready.json"
    ready = KernelReadyInfo(
        transport="tcp",
        host="127.0.0.1",
        port=43210,
        pid=123,
        kernel_version="0.1.0",
        protocol_version="1",
    )

    atomic_write_ready_file(path, ready)

    assert json.loads(path.read_text(encoding="utf-8")) == ready.model_dump(mode="json")
    if sys.platform != "win32":
        assert path.stat().st_mode & 0o077 == 0
    assert not list(path.parent.glob("*.tmp"))


def test_tcp_listener_reports_actual_random_port(tmp_path: Path) -> None:
    options = ServerOptions(
        listen_mode="tcp",
        auth_token="secret",
        host="127.0.0.1",
        port=0,
        ready_file=str(tmp_path / "ready.json"),
    )

    listener, ready = create_listener(options.settings())
    try:
        assert ready.transport == "tcp"
        assert ready.host == "127.0.0.1"
        assert ready.port is not None and ready.port > 0
        with socket.create_connection((ready.host, ready.port), timeout=1):
            pass
    finally:
        listener.close()


@pytest.mark.skipif(
    not hasattr(socket, "AF_UNIX") or sys.platform == "win32",
    reason="Unix sockets are not used on this platform",
)
def test_unix_listener_is_private_and_cleanup_removes_socket(tmp_path: Path) -> None:
    short_runtime = Path(tempfile.mkdtemp(prefix="lazytool-ready-", dir="/private/tmp"))
    socket_path = short_runtime / "kernel.sock"
    options = ServerOptions(
        listen_mode="unix",
        auth_token="secret",
        socket_path=str(socket_path),
        ready_file=str(tmp_path / "ready.json"),
    )

    try:
        listener, ready = create_listener(options.settings())
        listener.close()

        assert ready.socket_path == str(socket_path)
        assert socket_path.exists()
        assert os.stat(socket_path).st_mode & 0o077 == 0

        remove_runtime_file(socket_path)
        assert not socket_path.exists()
    finally:
        shutil.rmtree(short_runtime, ignore_errors=True)
