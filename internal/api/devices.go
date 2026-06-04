package api

import (
	"github.com/ruzenie/lazy-tool/internal/core"
)

func (s *Server) ListDevices() ([]core.Device, error) {
	if s == nil || s.store == nil {
		return nil, errString("device store is not configured")
	}
	return s.store.ListDevices()
}

func (s *Server) GetDevice(id string) (core.Device, error) {
	if s == nil || s.store == nil {
		return core.Device{}, errString("device store is not configured")
	}
	return s.store.GetDevice(id)
}
