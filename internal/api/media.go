package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/mediaproviders"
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
