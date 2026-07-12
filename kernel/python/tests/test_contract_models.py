from lazytool_kernel.contracts import ErrorEnvelope, EventEnvelope, HealthResponse


def test_health_response_uses_stable_wire_names() -> None:
    response = HealthResponse(kernel_version="1.2.3")

    assert response.model_dump() == {
        "status": "ok",
        "kernel_version": "1.2.3",
    }


def test_event_envelope_generates_stable_ids_and_utc_timestamp() -> None:
    event = EventEnvelope(type="kernel.ready", payload={"ready": True})

    payload = event.model_dump(mode="json")
    assert event.event_id.startswith("evt_")
    assert payload["created_at"].endswith("Z")


def test_error_envelope_factory_creates_machine_readable_error() -> None:
    envelope = ErrorEnvelope.create(
        "backend.timeout",
        "timed out",
        {"timeout_ms": 10},
    )

    assert envelope.error.code == "backend.timeout"
    assert envelope.error.details == {"timeout_ms": 10}
    assert envelope.trace_id.startswith("trace_")
