.PHONY: test-research-real-web

test-research-real-web:
	LAZYTOOL_RESEARCH_REAL_WEB=1 go test ./internal/api -run TestResearchRunRealWebAcceptance -count=1
