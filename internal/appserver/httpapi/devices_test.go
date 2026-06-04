package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/core"
)

type fakeDevicesBackend struct {
	devices []core.Device
	device  core.Device
}

func (b *fakeDevicesBackend) ListDevices() ([]core.Device, error) {
	return append([]core.Device(nil), b.devices...), nil
}

func (b *fakeDevicesBackend) GetDevice(id string) (core.Device, error) {
	return b.device, nil
}

func TestListDevicesHandler(t *testing.T) {
	backend := &fakeDevicesBackend{devices: []core.Device{{ID: "local-mac", Name: "Mac", Platform: "macos"}}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/devices", nil)

	ListDevicesHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var devices []core.Device
	if err := json.Unmarshal(rec.Body.Bytes(), &devices); err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "local-mac" {
		t.Fatalf("devices = %#v", devices)
	}
}
