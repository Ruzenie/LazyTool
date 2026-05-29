package api

import "testing"

func TestInferDiscussionTopic(t *testing.T) {
	cases := []struct{ in, want string }{
		{"帮我创建一个讨论 登录方案设计", "登录方案设计"},
		{"讨论一下缓存策略", "缓存策略"},
		{"讨论", "新讨论"},
		{"", "新讨论"},
	}
	for _, c := range cases {
		if got := inferDiscussionTopic(c.in); got != c.want {
			t.Errorf("inferDiscussionTopic(%q)=%q want %q", c.in, got, c.want)
		}
	}
	long := "话题"
	for i := 0; i < 100; i++ {
		long += "字"
	}
	if got := []rune(inferDiscussionTopic(long)); len(got) > 80 {
		t.Errorf("topic not truncated to 80 runes, got %d", len(got))
	}
}

func TestInferDiscussionMaxRounds(t *testing.T) {
	cases := []struct{ in, want string }{
		{"讨论3轮", "3"},
		{"只来1轮", "2"},
		{"来20轮", "8"},
		{"没有数字", "3"},
	}
	for _, c := range cases {
		if got := inferDiscussionMaxRounds(c.in); got != c.want {
			t.Errorf("inferDiscussionMaxRounds(%q)=%q want %q", c.in, got, c.want)
		}
	}
}

func TestExtractPID(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"关闭 pid 1234", 1234},
		{"kill 1", 0},
		{"没有数字", 0},
	}
	for _, c := range cases {
		if got := extractPID(c.in); got != c.want {
			t.Errorf("extractPID(%q)=%d want %d", c.in, got, c.want)
		}
	}
}

func TestParseAgentJSON(t *testing.T) {
	resp, err := parseAgentJSON(`prefix {"message":"hi","actions":[]} suffix`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Message != "hi" {
		t.Errorf("bad message %q", resp.Message)
	}
	if _, err := parseAgentJSON("not json at all"); err == nil {
		t.Error("expected error for non-json input")
	}
}

func TestEnsureAgentIntentActionsAddsDiscussion(t *testing.T) {
	actions := ensureAgentIntentActions("帮我创建一个讨论 登录方案", nil)
	var hasNav, hasStart bool
	var topic string
	for _, a := range actions {
		if a.Type == "navigate" && a.Target == "discussion" {
			hasNav = true
		}
		if a.Type == "start_discussion" {
			hasStart = true
			topic = a.Payload["topic"]
		}
	}
	if !hasNav || !hasStart {
		t.Fatalf("expected navigate+start_discussion, got %#v", actions)
	}
	if topic == "" {
		t.Error("expected topic to be filled")
	}
}

