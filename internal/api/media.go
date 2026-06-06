package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/mediaproviders"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

type mediaService interface {
	GenerateImage(context.Context, mediaproviders.ImageRequest) (mediaproviders.ImageResult, error)
	StartVideo(context.Context, mediaproviders.VideoRequest) (mediaproviders.MediaTask, error)
	GetTask(context.Context, string) (mediaproviders.MediaTask, error)
}

func (s *Server) GetMediaConfig() config.MediaConfig {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	if s.cfg == nil {
		return config.MediaConfig{}
	}
	return s.cfg.Media
}

func (s *Server) UpdateMediaConfig(req config.MediaConfig) (config.MediaConfig, error) {
	if s.cfg == nil || s.cfgPath == "" {
		return config.MediaConfig{}, errString("config is not writable")
	}
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	s.cfg.Media = req
	if err := config.Save(s.cfgPath, s.cfg); err != nil {
		return config.MediaConfig{}, err
	}
	if err := s.rebuildMediaServiceLocked(); err != nil {
		return config.MediaConfig{}, err
	}
	return s.cfg.Media, nil
}

func (s *Server) GenerateImage(ctx context.Context, req mediaproviders.ImageRequest) (mediaproviders.ImageResult, error) {
	s.cfgMu.RLock()
	service := s.mediaService
	s.cfgMu.RUnlock()
	if service == nil {
		return mediaproviders.ImageResult{}, mediaproviders.Error{Code: mediaproviders.ErrProviderNotConfigured, Message: "media service is not configured"}
	}
	return service.GenerateImage(ctx, req)
}

type serverMediaToolProvider struct {
	s *Server
}

func (p serverMediaToolProvider) GenerateImage(ctx context.Context, req tools.MediaImageRequest) (tools.MediaImageResult, error) {
	result, err := p.s.GenerateImage(ctx, mediaproviders.ImageRequest{
		Prompt:   req.Prompt,
		Model:    req.Model,
		Size:     req.Size,
		Provider: req.Provider,
		Count:    req.Count,
		Options:  req.Options,
	})
	if err != nil {
		return tools.MediaImageResult{}, err
	}
	items := make([]tools.MediaItem, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, tools.MediaItem{
			ID:       item.ID,
			Kind:     string(item.Kind),
			LocalURL: item.LocalURL,
		})
	}
	return tools.MediaImageResult{Items: items}, nil
}

func (p serverMediaToolProvider) StartVideo(ctx context.Context, req tools.MediaVideoRequest) (tools.MediaTask, error) {
	task, err := p.s.StartVideo(ctx, mediaproviders.VideoRequest{
		Prompt:         req.Prompt,
		Model:          req.Model,
		DurationSecond: req.DurationSeconds,
		AspectRatio:    req.AspectRatio,
		Provider:       req.Provider,
		Options:        req.Options,
	})
	if err != nil {
		return tools.MediaTask{}, err
	}
	return tools.MediaTask{
		ID:     task.ID,
		Kind:   string(task.Kind),
		Status: string(task.Status),
	}, nil
}

func (s *Server) StartVideo(ctx context.Context, req mediaproviders.VideoRequest) (mediaproviders.MediaTask, error) {
	s.cfgMu.RLock()
	service := s.mediaService
	s.cfgMu.RUnlock()
	if service == nil {
		return mediaproviders.MediaTask{}, mediaproviders.Error{Code: mediaproviders.ErrProviderNotConfigured, Message: "media service is not configured"}
	}
	return service.StartVideo(ctx, req)
}

func (s *Server) GetMediaTask(ctx context.Context, id string) (mediaproviders.MediaTask, error) {
	s.cfgMu.RLock()
	service := s.mediaService
	s.cfgMu.RUnlock()
	if service == nil {
		return mediaproviders.MediaTask{}, mediaproviders.Error{Code: mediaproviders.ErrProviderNotConfigured, Message: "media service is not configured"}
	}
	return service.GetTask(ctx, id)
}

func (s *Server) ServeMediaFile(w http.ResponseWriter, r *http.Request, name string) {
	s.cfgMu.RLock()
	outputDir := ""
	if s.cfg != nil {
		outputDir = s.cfg.Media.OutputDir
	}
	s.cfgMu.RUnlock()
	if outputDir == "" {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(outputDir, filepath.Base(name))
	if _, err := os.Stat(path); err != nil {
		http.NotFound(w, r)
		return
	}
	safeReq := r.Clone(r.Context())
	safeReq.URL.Path = "/api/media/files/" + filepath.Base(name)
	http.ServeFile(w, safeReq, path)
}

func (s *Server) rebuildMediaServiceLocked() error {
	if s.cfg == nil {
		s.mediaService = nil
		return nil
	}
	outputDir := s.cfg.Media.OutputDir
	if outputDir == "" {
		outputDir = filepath.Join(s.cfg.Server.DataDir, "generated-media")
		s.cfg.Media.OutputDir = outputDir
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return err
	}
	s.mediaService = mediaproviders.NewService(mediaproviders.ServiceOptions{
		Config:   *s.cfg,
		Adapters: mediaproviders.DefaultAdapters(),
		Storage:  mediaproviders.NewStorage(outputDir, "/api/media/files"),
		Tasks:    mediaproviders.NewTaskStore(outputDir),
	})
	return nil
}
