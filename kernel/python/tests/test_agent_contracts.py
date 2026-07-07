from collections.abc import AsyncIterator

from lazytool_kernel.modules.agent.contracts import AgentEvent, AgentGraphEngine, AgentRunRef, AgentRunRequest


def test_agent_graph_engine_contract_is_framework_adapter_boundary() -> None:
    class RecordingGraphEngine:
        async def run(self, request: AgentRunRequest) -> AgentRunRef:
            return AgentRunRef(run_id="run_1", session_id=request.session_id)

        async def stream(self, run_id: str) -> AsyncIterator[AgentEvent]:
            yield AgentEvent(run_id=run_id, type="agent.started", payload={})

        async def cancel(self, run_id: str) -> None:
            return None

    engine = RecordingGraphEngine()
    assert isinstance(engine, AgentGraphEngine)
