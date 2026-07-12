import pytest

from lazytool_kernel.server import ServerOptions, build_uvicorn_config


def test_ipc_requires_socket_path() -> None:
    with pytest.raises(ValueError, match="socket_path is required"):
        ServerOptions(
            listen_mode="unix",
            auth_token="secret",
            socket_path="",
            ready_file="/tmp/ready.json",
        )


def test_tcp_rejects_non_loopback_host() -> None:
    with pytest.raises(ValueError, match="loopback"):
        ServerOptions(
            listen_mode="tcp",
            auth_token="secret",
            host="0.0.0.0",
            port=8080,
            ready_file="/tmp/ready.json",
        )


def test_tcp_config_uses_host_and_port() -> None:
    options = ServerOptions(
        listen_mode="tcp",
        auth_token="secret",
        host="127.0.0.1",
        port=8080,
        ready_file="/tmp/ready.json",
    )
    config = build_uvicorn_config(options)
    assert config.host == "127.0.0.1"
    assert config.port == 8080
    assert config.uds is None


def test_unix_config_uses_unix_socket() -> None:
    options = ServerOptions(
        listen_mode="unix",
        auth_token="secret",
        socket_path="/tmp/lazytool.sock",
        ready_file="/tmp/ready.json",
    )
    config = build_uvicorn_config(options)
    assert config.uds == "/tmp/lazytool.sock"


def test_ready_file_is_required() -> None:
    with pytest.raises(ValueError, match="ready_file is required"):
        ServerOptions(listen_mode="tcp", auth_token="secret", ready_file="")
