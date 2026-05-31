package agenthost

func init() {
	registerExecutor(hostedExecutor{
		name:    "codex",
		command: CommandSpec{Name: "codex"},
		parser:  CodexParser{},
	})
}
