import json
import pathlib
import tempfile
import unittest

from lazytool_kernel.app import create_app
from lazytool_kernel.config import KernelSettings
from lazytool_kernel.contract_export import export_contracts
from lazytool_kernel.contracts import ErrorEnvelope, EventEnvelope, KernelReadyInfo


ROOT = pathlib.Path(__file__).resolve().parents[1]


def app_openapi() -> dict:
    app = create_app(
        KernelSettings(
            auth_token="contract-token",
            listen_mode="tcp",
            host="127.0.0.1",
            port=0,
        ),
        modules=[],
    )
    return app.openapi()


class ContractTests(unittest.TestCase):
    def test_real_app_exposes_authenticated_internal_routes(self) -> None:
        spec = app_openapi()

        self.assertIn("/api/health", spec["paths"])
        self.assertIn("/api/events", spec["paths"])
        self.assertIn("InternalBearerAuth", spec["components"]["securitySchemes"])
        for path, operations in spec["paths"].items():
            if not path.startswith("/api/"):
                continue
            for operation in operations.values():
                self.assertEqual(operation["security"], [{"InternalBearerAuth": []}])
        event_content = spec["paths"]["/api/events"]["get"]["responses"]["200"]["content"]
        self.assertIn("application/x-ndjson", event_content)
        self.assertEqual(event_content["application/x-ndjson"]["schema"]["title"], "EventEnvelope")

    def test_exported_schemas_come_from_pydantic_models(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            output = pathlib.Path(directory)
            export_contracts(output)

            events = json.loads((output / "events.schema.json").read_text(encoding="utf-8"))
            errors = json.loads((output / "errors.schema.json").read_text(encoding="utf-8"))
            ready = json.loads((output / "ready.schema.json").read_text(encoding="utf-8"))
            openapi = json.loads((output / "internal-api.openapi.json").read_text(encoding="utf-8"))

        self.assertEqual(events, EventEnvelope.model_json_schema(mode="serialization"))
        self.assertEqual(errors, ErrorEnvelope.model_json_schema(mode="serialization"))
        self.assertEqual(ready, KernelReadyInfo.model_json_schema(mode="serialization"))
        self.assertEqual(
            openapi["components"]["schemas"]["KernelReadyInfo"],
            KernelReadyInfo.model_json_schema(mode="serialization"),
        )

    def test_contract_export_is_deterministic(self) -> None:
        with tempfile.TemporaryDirectory() as first, tempfile.TemporaryDirectory() as second:
            export_contracts(pathlib.Path(first))
            export_contracts(pathlib.Path(second))

            for filename in (
                "internal-api.openapi.json",
                "events.schema.json",
                "errors.schema.json",
                "ready.schema.json",
            ):
                self.assertEqual(
                    (pathlib.Path(first) / filename).read_bytes(),
                    (pathlib.Path(second) / filename).read_bytes(),
                )


if __name__ == "__main__":
    unittest.main()
