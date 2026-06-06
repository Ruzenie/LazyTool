package mediaproviders

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"github.com/ruzenie/lazy-tool/internal/config"
)

const (
	ErrInvalidMediaRequest      ErrorCode = "invalid_media_request"
	ErrProviderNotConfigured    ErrorCode = "provider_not_configured"
	ErrProviderKindMismatch     ErrorCode = "provider_kind_mismatch"
	ErrUnsupportedMediaProtocol ErrorCode = "unsupported_media_protocol"
	ErrTaskPollFailed           ErrorCode = "task_poll_failed"
)

type mediaStorage interface {
	StoreBase64(MediaItem) (MediaItem, error)
	StoreURL(MediaItem) (MediaItem, error)
}

type mediaTaskStore interface {
	Save(MediaTask) error
	Get(string) (MediaTask, bool, error)
}

type ServiceOptions struct {
	Config   config.Config
	Adapters map[string]Adapter
	Storage  mediaStorage
	Tasks    mediaTaskStore
	Now      func() time.Time
	NewID    func() string
}

type Service struct {
	cfg      config.Config
	adapters map[string]Adapter
	storage  mediaStorage
	tasks    mediaTaskStore
	now      func() time.Time
	newID    func() string
}

func NewService(options ServiceOptions) *Service {
	now := options.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	newID := options.NewID
	if newID == nil {
		newID = randomID
	}
	return &Service{
		cfg:      options.Config,
		adapters: options.Adapters,
		storage:  options.Storage,
		tasks:    options.Tasks,
		now:      now,
		newID:    newID,
	}
}

func (s *Service) GenerateImage(ctx context.Context, req ImageRequest) (ImageResult, error) {
	if strings.TrimSpace(req.Prompt) == "" {
		return ImageResult{}, Error{Code: ErrInvalidMediaRequest, Message: "prompt is required"}
	}
	providerName, provider, model, adapter, err := s.resolve(req.Provider, req.Model, KindImage)
	if err != nil {
		return ImageResult{}, err
	}
	req.Provider = providerName
	req.Model = model

	result, err := adapter.GenerateImage(ctx, provider, req)
	if err != nil {
		return ImageResult{}, err
	}
	result.Items = s.persistMediaItems(result.Items, KindImage, providerName, model, req.Prompt)
	return result, nil
}

func (s *Service) StartVideo(ctx context.Context, req VideoRequest) (MediaTask, error) {
	if strings.TrimSpace(req.Prompt) == "" {
		return MediaTask{}, Error{Code: ErrInvalidMediaRequest, Message: "prompt is required"}
	}
	providerName, provider, model, adapter, err := s.resolve(req.Provider, req.Model, KindVideo)
	if err != nil {
		return MediaTask{}, err
	}
	req.Provider = providerName
	req.Model = model

	task, err := adapter.StartVideo(ctx, provider, req)
	if err != nil {
		return MediaTask{}, err
	}
	now := s.now()
	if task.ID == "" {
		task.ID = s.newID()
	}
	if task.Kind == "" {
		task.Kind = KindVideo
	}
	if task.Status == "" {
		task.Status = TaskStatusQueued
	}
	if task.Provider == "" {
		task.Provider = providerName
	}
	if task.Model == "" {
		task.Model = model
	}
	if task.Prompt == "" {
		task.Prompt = req.Prompt
	}
	if task.CreatedAt.IsZero() {
		task.CreatedAt = now
	}
	if task.UpdatedAt.IsZero() {
		task.UpdatedAt = now
	}
	if s.tasks != nil {
		if err := s.tasks.Save(task); err != nil {
			return MediaTask{}, err
		}
	}
	return task, nil
}

func (s *Service) GetTask(ctx context.Context, id string) (MediaTask, error) {
	if strings.TrimSpace(id) == "" {
		return MediaTask{}, Error{Code: ErrInvalidMediaRequest, Message: "task id is required"}
	}
	if s.tasks == nil {
		return MediaTask{}, Error{Code: ErrTaskNotFound}
	}
	task, ok, err := s.tasks.Get(id)
	if err != nil {
		return MediaTask{}, err
	}
	if !ok {
		return MediaTask{}, Error{Code: ErrTaskNotFound}
	}
	if task.Status != TaskStatusQueued && task.Status != TaskStatusRunning {
		return task, nil
	}

	providerName, provider, model, adapter, err := s.resolve(task.Provider, task.Model, KindVideo)
	if err != nil {
		return MediaTask{}, err
	}
	updated, err := adapter.PollTask(ctx, provider, task)
	if err != nil {
		return MediaTask{}, Error{Code: ErrTaskPollFailed, Message: err.Error()}
	}
	updated = mergePolledTask(task, updated, providerName, model, s.now())
	if updated.Status == TaskStatusSucceeded {
		updated.Result = s.persistMediaItems(updated.Result, KindVideo, providerName, model, updated.Prompt)
	}
	if err := s.tasks.Save(updated); err != nil {
		return MediaTask{}, err
	}
	return updated, nil
}

func (s *Service) resolve(providerOverride, modelOverride string, kind Kind) (string, config.Provider, string, Adapter, error) {
	providerName := strings.TrimSpace(providerOverride)
	model := strings.TrimSpace(modelOverride)
	defaults := s.cfg.Media.Image
	if kind == KindVideo {
		defaults = s.cfg.Media.Video
	}
	if providerName == "" {
		providerName = strings.TrimSpace(defaults.Provider)
	}
	if model == "" {
		model = strings.TrimSpace(defaults.Model)
	}
	if providerName == "" {
		return "", config.Provider{}, "", nil, Error{Code: ErrProviderNotConfigured, Message: "provider is required"}
	}
	provider, ok := s.cfg.Providers[providerName]
	if !ok || strings.TrimSpace(provider.APIKey) == "" {
		return "", config.Provider{}, "", nil, Error{Code: ErrProviderNotConfigured, Message: providerName}
	}
	if Kind(config.NormalizeProviderKind(provider.Kind)) != kind {
		return "", config.Provider{}, "", nil, Error{Code: ErrProviderKindMismatch, Message: providerName}
	}
	if model == "" {
		model = strings.TrimSpace(provider.DefaultModel)
	}
	if !providerHasModel(provider, model) {
		return "", config.Provider{}, "", nil, Error{Code: ErrInvalidMediaRequest, Message: "model is not configured"}
	}
	protocol := strings.TrimSpace(provider.Protocol)
	if !SupportsProtocol(kind, protocol) {
		return "", config.Provider{}, "", nil, Error{Code: ErrUnsupportedMediaProtocol, Message: protocol}
	}
	adapter, ok := s.adapters[protocol]
	if !ok || adapter == nil {
		return "", config.Provider{}, "", nil, Error{Code: ErrUnsupportedMediaProtocol, Message: protocol}
	}
	return providerName, provider, model, adapter, nil
}

func (s *Service) persistMediaItems(items []MediaItem, kind Kind, providerName, model, prompt string) []MediaItem {
	if len(items) == 0 {
		return items
	}
	persisted := make([]MediaItem, len(items))
	for i, item := range items {
		if item.ID == "" {
			item.ID = s.newID()
		}
		if item.Kind == "" {
			item.Kind = kind
		}
		if item.Provider == "" {
			item.Provider = providerName
		}
		if item.Model == "" {
			item.Model = model
		}
		if item.Prompt == "" {
			item.Prompt = prompt
		}
		if item.CreatedAt.IsZero() {
			item.CreatedAt = s.now()
		}
		if s.storage != nil {
			if strings.TrimSpace(item.Base64Data) != "" {
				if stored, err := s.storage.StoreBase64(item); err == nil {
					item = stored
				}
			} else {
				if stored, err := s.storage.StoreURL(item); err == nil {
					item = stored
				}
			}
		}
		persisted[i] = item
	}
	return persisted
}

func providerHasModel(provider config.Provider, model string) bool {
	model = strings.TrimSpace(model)
	if model == "" {
		return false
	}
	if strings.TrimSpace(provider.DefaultModel) == model {
		return true
	}
	for _, candidate := range provider.Models {
		if strings.TrimSpace(candidate) == model {
			return true
		}
	}
	return false
}

func mergePolledTask(previous, updated MediaTask, providerName, model string, now time.Time) MediaTask {
	if updated.ID == "" {
		updated.ID = previous.ID
	}
	if updated.RemoteID == "" {
		updated.RemoteID = previous.RemoteID
	}
	if updated.Kind == "" {
		updated.Kind = previous.Kind
	}
	if updated.Kind == "" {
		updated.Kind = KindVideo
	}
	if updated.Provider == "" {
		updated.Provider = providerName
	}
	if updated.Model == "" {
		updated.Model = model
	}
	if updated.Prompt == "" {
		updated.Prompt = previous.Prompt
	}
	if updated.CreatedAt.IsZero() {
		updated.CreatedAt = previous.CreatedAt
	}
	if updated.UpdatedAt.IsZero() {
		updated.UpdatedAt = now
	}
	return updated
}

func randomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return hex.EncodeToString([]byte(time.Now().UTC().Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(b[:])
}
