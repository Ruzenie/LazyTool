"""从真实 Kernel 应用与 Pydantic 模型导出跨语言契约。"""

from __future__ import annotations

import json
from pathlib import Path

from .app import create_app
from .config import KernelSettings
from .contracts import ErrorEnvelope, EventEnvelope, KernelReadyInfo


def export_contracts(output_dir: Path) -> None:
    output_dir.mkdir(parents=True, exist_ok=True)
    app = create_app(
        KernelSettings(
            auth_token="contract-export-token",
            listen_mode="tcp",
            host="127.0.0.1",
            port=0,
        ),
        modules=[],
    )
    openapi = app.openapi()
    ready_schema = KernelReadyInfo.model_json_schema(mode="serialization")
    openapi.setdefault("components", {}).setdefault("schemas", {})["KernelReadyInfo"] = ready_schema
    _write_json(output_dir / "internal-api.openapi.json", openapi)
    _write_json(
        output_dir / "events.schema.json",
        EventEnvelope.model_json_schema(mode="serialization"),
    )
    _write_json(
        output_dir / "errors.schema.json",
        ErrorEnvelope.model_json_schema(mode="serialization"),
    )
    _write_json(output_dir / "ready.schema.json", ready_schema)


def _write_json(path: Path, payload: dict[str, object]) -> None:
    path.write_text(
        json.dumps(payload, ensure_ascii=False, indent=2, sort_keys=True) + "\n",
        encoding="utf-8",
    )


def main() -> None:
    export_contracts(Path(__file__).resolve().parents[3] / "contracts")


if __name__ == "__main__":
    main()
