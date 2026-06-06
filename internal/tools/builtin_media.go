package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/automation"
)

func init() {
	registerBuiltin(func(e DefaultExecutors) ToolDefinition {
		return mediaGenerateImageDefinition(e.Media)
	})
	registerBuiltin(func(e DefaultExecutors) ToolDefinition {
		return mediaGenerateVideoDefinition(e.Media)
	})
}

func mediaGenerateImageDefinition(provider MediaProvider) ToolDefinition {
	return ToolDefinition{
		Name:            "media.generate_image",
		Title:           "生成图片",
		Description:     "根据提示词生成图片并返回本地媒体链接。需要网络权限。",
		Category:        CategoryMedia,
		InputSchema:     mediaImageInputSchema(),
		Risk:            RiskLow,
		Permissions:     []Permission{automation.PermissionNetwork},
		SupportsPreview: true,
		AllowWhitelist:  false,
		Fingerprint:     stringFingerprint("prompt"),
		Summary: func(input map[string]any) string {
			return "生成图片：" + stringInput(input, "prompt")
		},
		Executor: mediaImageExecutor{provider: provider},
	}
}

func mediaGenerateVideoDefinition(provider MediaProvider) ToolDefinition {
	return ToolDefinition{
		Name:            "media.generate_video",
		Title:           "生成视频",
		Description:     "根据提示词启动视频生成任务并返回任务状态。需要网络权限。",
		Category:        CategoryMedia,
		InputSchema:     mediaVideoInputSchema(),
		Risk:            RiskMedium,
		Permissions:     []Permission{automation.PermissionNetwork},
		SupportsPreview: true,
		AllowWhitelist:  false,
		Fingerprint:     stringFingerprint("prompt"),
		Summary: func(input map[string]any) string {
			return "生成视频：" + stringInput(input, "prompt")
		},
		Executor: mediaVideoExecutor{provider: provider},
	}
}

func mediaImageInputSchema() Schema {
	return Schema{Type: "object", Properties: map[string]SchemaProperty{
		"prompt":   {Type: "string", Description: "图片提示词"},
		"provider": {Type: "string", Description: "媒体提供商"},
		"model":    {Type: "string", Description: "模型名称"},
		"size":     {Type: "string", Description: "图片尺寸"},
		"count":    {Type: "integer", Description: "生成数量"},
		"options":  {Type: "object", Description: "提供商特定选项"},
	}, Required: []string{"prompt"}}
}

func mediaVideoInputSchema() Schema {
	return Schema{Type: "object", Properties: map[string]SchemaProperty{
		"prompt":           {Type: "string", Description: "视频提示词"},
		"provider":         {Type: "string", Description: "媒体提供商"},
		"model":            {Type: "string", Description: "模型名称"},
		"duration_seconds": {Type: "integer", Description: "视频时长（秒）"},
		"aspect_ratio":     {Type: "string", Description: "画面比例"},
		"options":          {Type: "object", Description: "提供商特定选项"},
	}, Required: []string{"prompt"}}
}

type mediaImageExecutor struct {
	provider MediaProvider
}

func (e mediaImageExecutor) Execute(ctx context.Context, _ Context, preview automation.Preview) (automation.Receipt, error) {
	if e.provider == nil {
		return automation.Receipt{}, fmt.Errorf("media capability is not configured")
	}
	prompt := strings.TrimSpace(stringInput(preview.Input, "prompt"))
	if prompt == "" {
		return automation.Receipt{}, fmt.Errorf("prompt is required")
	}
	result, err := e.provider.GenerateImage(ctx, MediaImageRequest{
		Prompt:   prompt,
		Provider: stringInput(preview.Input, "provider"),
		Model:    stringInput(preview.Input, "model"),
		Size:     stringInput(preview.Input, "size"),
		Count:    intInput(preview.Input, "count"),
		Options:  objectInput(preview.Input, "options"),
	})
	if err != nil {
		return automation.Receipt{}, err
	}
	payload, _ := json.Marshal(result)
	return automation.Receipt{
		Status:  "success",
		Action:  "media.generate_image",
		Summary: string(payload),
		Risk:    RiskLow,
	}, nil
}

type mediaVideoExecutor struct {
	provider MediaProvider
}

func (e mediaVideoExecutor) Execute(ctx context.Context, _ Context, preview automation.Preview) (automation.Receipt, error) {
	if e.provider == nil {
		return automation.Receipt{}, fmt.Errorf("media capability is not configured")
	}
	prompt := strings.TrimSpace(stringInput(preview.Input, "prompt"))
	if prompt == "" {
		return automation.Receipt{}, fmt.Errorf("prompt is required")
	}
	task, err := e.provider.StartVideo(ctx, MediaVideoRequest{
		Prompt:          prompt,
		Provider:        stringInput(preview.Input, "provider"),
		Model:           stringInput(preview.Input, "model"),
		DurationSeconds: intInput(preview.Input, "duration_seconds"),
		AspectRatio:     stringInput(preview.Input, "aspect_ratio"),
		Options:         objectInput(preview.Input, "options"),
	})
	if err != nil {
		return automation.Receipt{}, err
	}
	payload, _ := json.Marshal(task)
	return automation.Receipt{
		Status:  "success",
		Action:  "media.generate_video",
		Summary: string(payload),
		Risk:    RiskMedium,
	}, nil
}
