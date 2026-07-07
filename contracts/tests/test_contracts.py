import json
import pathlib
import unittest


ROOT = pathlib.Path(__file__).resolve().parents[1]


class ContractTests(unittest.TestCase):
    def load_json(self, name: str) -> dict:
        with (ROOT / name).open("r", encoding="utf-8") as handle:
            return json.load(handle)

    def test_openapi_exposes_phase1_routes(self) -> None:
        spec = self.load_json("internal-api.openapi.json")
        self.assertEqual(spec["openapi"], "3.1.0")
        self.assertIn("/api/health", spec["paths"])
        self.assertIn("/api/events", spec["paths"])
        self.assertIn("InternalBearerAuth", spec["components"]["securitySchemes"])

    def test_event_schema_has_required_envelope_fields(self) -> None:
        schema = self.load_json("events.schema.json")
        self.assertEqual(
            schema["required"],
            ["event_id", "type", "payload", "created_at"],
        )
        self.assertEqual(schema["properties"]["run_id"]["type"], ["string", "null"])

    def test_error_schema_has_stable_machine_code(self) -> None:
        schema = self.load_json("errors.schema.json")
        error = schema["properties"]["error"]
        self.assertEqual(error["required"], ["code", "message", "details"])
        self.assertEqual(error["properties"]["code"]["type"], "string")


if __name__ == "__main__":
    unittest.main()
