package modelproviders

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/config"
)

type ProtocolInfo struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

type ConfigResponse struct {
	Name             string   `json:"name"`
	Kind             string   `json:"kind"`
	APIKeyConfigured bool     `json:"api_key_configured"`
	BaseURL          string   `json:"base_url"`
	DefaultModel     string   `json:"default_model"`
	Protocol         string   `json:"protocol"`
	Models           []string `json:"models"`
	Available        bool     `json:"available"`
}

type UpsertRequest struct {
	Name              string   `json:"name"`
	Kind              string   `json:"kind"`
	APIKey            *string  `json:"api_key"`
	ClearAPIKey       bool     `json:"clear_api_key"`
	BaseURL           string   `json:"base_url"`
	DefaultModel      string   `json:"default_model"`
	Protocol          string   `json:"protocol"`
	Models            []string `json:"models"`
	SetAsAgentDefault bool     `json:"set_as_agent_default"`
}

type ProbeModelsRequest struct {
	APIKey   string `json:"api_key"`
	BaseURL  string `json:"base_url"`
	Kind     string `json:"kind"`
	Protocol string `json:"protocol"`
}

var (
	ErrInvalidInput     = errors.New("invalid provider input")
	ErrProviderExists   = errors.New("provider already exists")
	ErrProviderNotFound = errors.New("provider not found")
	ErrNoLLMProviders   = errors.New("no LLM providers configured")

	providerNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
)

type InvalidInputError struct {
	Message string
}

func (e InvalidInputError) Error() string {
	return e.Message
}

func (e InvalidInputError) Is(target error) bool {
	return target == ErrInvalidInput
}

func InvalidInput(message string) error {
	return InvalidInputError{Message: message}
}

func Protocols() []ProtocolInfo {
	return []ProtocolInfo{
		{
			ID:          "anthropic_messages",
			Label:       "Anthropic Messages (原生)",
			Description: "Anthropic /messages 协议。",
		},
		{
			ID:          "openai_chat_completions",
			Label:       "OpenAI API 兼容",
			Description: "OpenAI 兼容 /chat/completions 协议，可用于文本或兼容服务的图片/视频模型。",
		},
		{
			ID:          "openai_responses_api",
			Label:       "OpenAI Responses API 兼容",
			Description: "OpenAI /responses 协议，可用于支持 Responses 的兼容服务。",
		},
		{
			ID:          "gemini_generate_content",
			Label:       "Gemini Native generateContent (需开启路由)",
			Description: "Google Gemini generateContent 协议。",
		},
		{ID: "openai_images", Label: "OpenAI Images", Description: "OpenAI Images API。"},
		{ID: "gemini_image", Label: "Gemini Image", Description: "Gemini 图像生成协议。"},
		{ID: "stability_image", Label: "Stability Image", Description: "Stability AI 图像生成协议。"},
		{ID: "gemini_video", Label: "Gemini Video", Description: "Gemini / Veo 视频生成协议。"},
		{ID: "replicate_predictions", Label: "Replicate Predictions", Description: "Replicate 预测任务协议。"},
		{ID: "fal_queue", Label: "fal Queue", Description: "fal 队列任务协议。"},
		{ID: "runway_video", Label: "Runway Video", Description: "Runway 视频生成协议。"},
		{ID: "custom_http_json", Label: "Custom HTTP JSON", Description: "自定义 HTTP JSON 媒体生成协议。"},
	}
}

func ProviderFromRequest(req UpsertRequest, existing config.Provider) (config.Provider, error) {
	kind := config.NormalizeProviderKind(req.Kind)
	if !SupportedKind(kind) {
		return config.Provider{}, InvalidInput("unsupported provider kind")
	}
	protocol := config.NormalizeProtocol(req.Protocol)
	if !SupportedProtocolForKind(kind, protocol) {
		if kind == "text" {
			return config.Provider{}, InvalidInput("unsupported protocol")
		}
		return config.Provider{}, InvalidInput("unsupported protocol for provider kind")
	}

	baseURL := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if baseURL == "" {
		return config.Provider{}, InvalidInput("base_url is required")
	}
	defaultModel := strings.TrimSpace(req.DefaultModel)
	if defaultModel == "" {
		return config.Provider{}, InvalidInput("default_model is required")
	}

	apiKey := existing.APIKey
	if req.APIKey != nil {
		apiKey = strings.TrimSpace(*req.APIKey)
	}
	if req.ClearAPIKey {
		apiKey = ""
	}

	return config.Provider{
		Kind:         kind,
		APIKey:       apiKey,
		BaseURL:      baseURL,
		DefaultModel: defaultModel,
		Protocol:     protocol,
		Models:       CleanModels(req.Models),
	}, nil
}

func ValidateName(name string) error {
	if !providerNameRe.MatchString(name) {
		return InvalidInput("provider name must start with a letter or digit and contain only letters, digits, underscore, or dash")
	}
	return nil
}

func ProviderResponse(name string, provider config.Provider) ConfigResponse {
	kind := config.NormalizeProviderKind(provider.Kind)
	protocol := config.NormalizeProtocol(provider.Protocol)
	if protocol == "" {
		protocol = provider.Protocol
	}
	return ConfigResponse{
		Name:             name,
		Kind:             kind,
		APIKeyConfigured: provider.APIKey != "",
		BaseURL:          provider.BaseURL,
		DefaultModel:     provider.DefaultModel,
		Protocol:         protocol,
		Models:           CleanModels(provider.Models),
		Available:        provider.APIKey != "",
	}
}

func ProviderConfigured(provider config.Provider) bool {
	return strings.TrimSpace(provider.APIKey) != ""
}

func CleanModels(models []string) []string {
	seen := map[string]bool{}
	cleaned := make([]string, 0, len(models))
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" || seen[model] {
			continue
		}
		seen[model] = true
		cleaned = append(cleaned, model)
	}
	return cleaned
}

func ApplyModelListHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "LazyTool/1.0")
}

func OpenAICompatibleModelsURL(baseURL string) string {
	urls := OpenAICompatibleModelURLs(baseURL)
	if len(urls) == 0 {
		return strings.TrimRight(baseURL, "/") + "/models"
	}
	return urls[0]
}

func OpenAICompatibleModelURLs(baseURL string) []string {
	parsed, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return []string{strings.TrimRight(baseURL, "/") + "/models"}
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) >= 2 && parts[len(parts)-2] == "chat" && parts[len(parts)-1] == "completions" {
		parts = append(parts[:len(parts)-2], "models")
	} else if len(parts) >= 1 && (parts[len(parts)-1] == "responses" || parts[len(parts)-1] == "completions") {
		parts[len(parts)-1] = "models"
	} else if len(parts) >= 2 && parts[len(parts)-2] == "images" && parts[len(parts)-1] == "generations" {
		parts = append(parts[:len(parts)-2], "models")
	} else if len(parts) == 1 && parts[0] == "" {
		parts = []string{"models"}
	} else {
		parts = append(parts, "models")
	}
	parsed.Path = "/" + strings.Join(parts, "/")
	parsed.RawQuery = ""
	parsed.Fragment = ""
	urls := []string{parsed.String()}
	if fallback := openAICompatibleVersionedModelsURL(baseURL); fallback != "" && fallback != urls[0] {
		urls = append(urls, fallback)
	}
	return urls
}

func openAICompatibleVersionedModelsURL(baseURL string) string {
	parsed, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) == 1 && parts[0] == "" {
		return ""
	}
	if pathContainsVersion(parts) {
		return ""
	}
	parsed.Path = "/" + strings.Join(append(parts, "v1", "models"), "/")
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String()
}

func pathContainsVersion(parts []string) bool {
	for _, part := range parts {
		if len(part) >= 2 && part[0] == 'v' {
			allDigits := true
			for _, r := range part[1:] {
				if r < '0' || r > '9' {
					allDigits = false
					break
				}
			}
			if allDigits {
				return true
			}
		}
	}
	return false
}

func SupportedProtocol(protocol string) bool {
	return SupportedProtocolForKind("text", protocol)
}

func SupportedKind(kind string) bool {
	switch kind {
	case "text", "image", "video":
		return true
	default:
		return false
	}
}

func SupportedProtocolForKind(kind, protocol string) bool {
	switch protocol {
	case "anthropic_messages", "gemini_generate_content":
		return kind == "text"
	case "openai_chat_completions", "openai_responses_api":
		return kind == "text" || kind == "image" || kind == "video"
	case "openai_images", "gemini_image", "stability_image":
		return kind == "image"
	case "gemini_video", "runway_video":
		return kind == "video"
	case "replicate_predictions", "fal_queue", "custom_http_json":
		return kind == "image" || kind == "video"
	default:
		return false
	}
}
