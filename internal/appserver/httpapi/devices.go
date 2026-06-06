package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/core"
)

type DevicesBackend interface {
	ListDevices() ([]core.Device, error)
	GetDevice(string) (core.Device, error)
}

func ListDevicesHandler(backend DevicesBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		devices, err := backend.ListDevices()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, devices)
	}
}

func GetDeviceHandler(backend DevicesBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		device, err := backend.GetDevice(chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, device)
	}
}
