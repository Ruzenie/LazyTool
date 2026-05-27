package rules

import (
	"os"
	"gopkg.in/yaml.v3"
)

type RuleFile struct {
	Rules []Rule `yaml:"rules"`
}

type Rule struct {
	Name string    `yaml:"name"`
	When Condition `yaml:"when"`
	Then []Action  `yaml:"then"`
}

type Condition struct {
	Device    string   `yaml:"device"`
	App       string   `yaml:"app"`
	AppAny    []string `yaml:"app_any"`
	Condition string   `yaml:"condition"`
}

type Action struct {
	Execute *ExecuteAction `yaml:"execute"`
	Notify  *NotifyAction  `yaml:"notify"`
}

type ExecuteAction struct {
	Executor string `yaml:"executor"`
	Prompt   string `yaml:"prompt"`
	Workdir  string `yaml:"workdir"`
}

type NotifyAction struct {
	Channel string `yaml:"channel"`
	Message string `yaml:"message"`
}

func ParseFile(path string) ([]Rule, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rf RuleFile
	if err := yaml.Unmarshal(data, &rf); err != nil {
		return nil, err
	}
	return rf.Rules, nil
}
