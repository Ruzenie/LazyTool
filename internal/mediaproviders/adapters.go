package mediaproviders

import (
	"context"

	"github.com/ruzenie/lazy-tool/internal/config"
)

type Adapter interface {
	GenerateImage(ctx context.Context, provider config.Provider, req ImageRequest) (ImageResult, error)
	StartVideo(ctx context.Context, provider config.Provider, req VideoRequest) (MediaTask, error)
	PollTask(ctx context.Context, provider config.Provider, task MediaTask) (MediaTask, error)
}

type UnsupportedAdapter struct{}

func (UnsupportedAdapter) GenerateImage(context.Context, config.Provider, ImageRequest) (ImageResult, error) {
	return ImageResult{}, Error{Code: ErrUnsupportedKind}
}

func (UnsupportedAdapter) StartVideo(context.Context, config.Provider, VideoRequest) (MediaTask, error) {
	return MediaTask{}, Error{Code: ErrUnsupportedKind}
}

func (UnsupportedAdapter) PollTask(context.Context, config.Provider, MediaTask) (MediaTask, error) {
	return MediaTask{}, Error{Code: ErrUnsupportedKind}
}
