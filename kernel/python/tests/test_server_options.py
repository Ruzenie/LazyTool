import pytest

from lazytool_kernel.server import ServerOptions, build_uvicorn_config


def test_ipc_requires_socket_path() -> None:
    with pytest.raises(ValueError, match="socket_path is required"):
        ServerOptions(listen_mode="ipc", auth_token="secret", socket_path="")


def test_tcp_rejects_non_loopback_host() -> None:
    with pytest.raises(ValueError, match="loopback"):
        ServerOptions(listen_mode="tcp", auth_token="secret", host="0.0.0.0", port=8080)


def test_tcp_config_uses_host_and_port() -> None:
    options = ServerOptions(listen_mode="tcp", auth_token="secret", host="127.0.0.1", port=8080)
    config = build_uvicorn_config(options)
    assert config.host == "127.0.0.1"
    assert config.port == 8080
    assert config.uds is None


def test_ipc_config_uses_unix_socket() -> None:
    options = ServerOptions(listen_mode="ipc", auth_token="secret", socket_path="/tmp/lazytool.sock")
    config = build_uvicorn_config(options)
    assert config.uds == "/tmp/lazytool.sock"
