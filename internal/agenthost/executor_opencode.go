package agenthost

func init() {
	registerExecutor(hostedExecutor{
		name:    "opencode",
		command: CommandSpec{Name: "opencode"},
		parser:  OpenCodeParser{},
	})
}
