package agenthost

func init() {
	registerExecutor(hostedExecutor{
		name:    "claude",
		aliases: []string{"claude-code"},
		command: CommandSpec{Name: "claude"},
		parser:  ClaudeParser{},
	})
}
