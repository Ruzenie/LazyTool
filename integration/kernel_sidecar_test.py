"""Real-process smoke test for the native PyInstaller Kernel sidecar."""

from __future__ import annotations

import http.client
import json
import os
import platform
import socket
import subprocess
import sys
import tempfile
import time
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]


def target_name() -> str:
    platform_name = {"darwin": "darwin", "win32": "win32", "linux": "linux"}[sys.platform]
    machine = platform.machine().lower()
    arch = "arm64" if machine in {"arm64", "aarch64"} else "x64"
    return f"{platform_name}-{arch}"


class UnixHTTPConnection(http.client.HTTPConnection):
    def __init__(self, socket_path: str) -> None:
        super().__init__("localhost", timeout=5)
        self.socket_path = socket_path

    def connect(self) -> None:
        self.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        self.sock.settimeout(self.timeout)
        self.sock.connect(self.socket_path)


def connection(ready: dict[str, object]) -> http.client.HTTPConnection:
    if ready["transport"] == "unix":
        return UnixHTTPConnection(str(ready["socket_path"]))
    return http.client.HTTPConnection(str(ready["host"]), int(ready["port"]), timeout=5)


def wait_for_ready(path: Path, process: subprocess.Popen[bytes]) -> dict[str, object]:
    deadline = time.monotonic() + 15
    while time.monotonic() < deadline:
        if process.poll() is not None:
            stderr = process.stderr.read().decode("utf-8", errors="replace") if process.stderr else ""
            raise AssertionError(f"Kernel exited before readiness ({process.returncode}):\n{stderr}")
        try:
            return json.loads(path.read_text(encoding="utf-8"))
        except (FileNotFoundError, json.JSONDecodeError):
            time.sleep(0.025)
    raise AssertionError("Kernel did not publish ready metadata")


def wait_for_removal(path: Path, timeout: float = 5) -> bool:
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if not path.exists():
            return True
        time.sleep(0.025)
    return not path.exists()


class KernelSidecarIntegrationTests(unittest.TestCase):
    def test_sidecar_health_auth_events_and_cleanup(self) -> None:
        executable_name = "lazytool-kernel.exe" if sys.platform == "win32" else "lazytool-kernel"
        executable = ROOT / "artifacts" / "kernel" / target_name() / executable_name
        self.assertTrue(executable.is_file(), f"missing sidecar: {executable}")
        token = "integration-secret-token"

        with tempfile.TemporaryDirectory(prefix="lazytool-sidecar-") as directory:
            runtime = Path(directory)
            ready_file = runtime / "ready.json"
            if sys.platform == "win32":
                args = [
                    str(executable),
                    "--listen",
                    "tcp",
                    "--host",
                    "127.0.0.1",
                    "--port",
                    "0",
                    "--ready-file",
                    str(ready_file),
                ]
            else:
                socket_path = runtime / "kernel.sock"
                args = [
                    str(executable),
                    "--listen",
                    "unix",
                    "--socket",
                    str(socket_path),
                    "--ready-file",
                    str(ready_file),
                ]
            process = subprocess.Popen(
                args,
                env={**os.environ, "LAZYTOOL_INTERNAL_TOKEN": token},
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
            )
            ready: dict[str, object] | None = None
            stderr = ""
            graceful_shutdown_requested = False
            try:
                ready = wait_for_ready(ready_file, process)
                self.assertEqual(ready["pid"], process.pid)

                client = connection(ready)
                client.request("GET", "/api/health", headers={"Authorization": f"Bearer {token}"})
                response = client.getresponse()
                self.assertEqual(response.status, 200)
                self.assertEqual(json.loads(response.read())["status"], "ok")
                client.close()

                client = connection(ready)
                client.request("GET", "/api/health", headers={"Authorization": "Bearer wrong"})
                response = client.getresponse()
                self.assertEqual(response.status, 401)
                self.assertEqual(json.loads(response.read())["error"]["code"], "auth.invalid_token")
                client.close()

                client = connection(ready)
                client.request(
                    "GET",
                    "/api/events?after_event_id=evt_missing",
                    headers={"Authorization": f"Bearer {token}"},
                )
                response = client.getresponse()
                self.assertEqual(response.status, 200)
                gap = json.loads(response.readline())
                started = json.loads(response.readline())
                self.assertEqual(gap["type"], "stream.gap")
                self.assertEqual(started["type"], "kernel.started")
                client.close()

                client = connection(ready)
                client.request(
                    "POST",
                    "/api/system/shutdown",
                    headers={"Authorization": f"Bearer {token}"},
                )
                response = client.getresponse()
                self.assertEqual(response.status, 202)
                self.assertEqual(json.loads(response.read())["status"], "stopping")
                client.close()
                graceful_shutdown_requested = True
            finally:
                try:
                    if not graceful_shutdown_requested:
                        process.terminate()
                    _stdout_bytes, stderr_bytes = process.communicate(timeout=8)
                except subprocess.TimeoutExpired:
                    process.kill()
                    _stdout_bytes, stderr_bytes = process.communicate(timeout=5)
                stderr = stderr_bytes.decode("utf-8", errors="replace")

            self.assertTrue(
                wait_for_removal(ready_file),
                f"ready file remained after exit code {process.returncode}:\n{stderr}",
            )
            if ready and ready.get("transport") == "unix":
                self.assertTrue(
                    wait_for_removal(Path(str(ready["socket_path"]))),
                    f"socket remained after exit code {process.returncode}:\n{stderr}",
                )


if __name__ == "__main__":
    unittest.main()
