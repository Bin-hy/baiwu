package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/binhy/binerp/server/internal/config"
)

func TestClientConfigIsPublic(t *testing.T) {
	ts, client, _ := testServer(t, false)
	resp, err := client.Get(ts.URL + "/api/client/config")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	var payload struct {
		ProductName     string            `json:"product_name"`
		UpdateAssetName string            `json:"update_asset_name"`
		UpdateAssets    map[string]string `json:"update_assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.ProductName != "百务" || payload.UpdateAssetName != "BinERP-macos-universal.pkg" {
		t.Fatalf("unexpected config: %+v", payload)
	}
	for _, key := range []string{"macos", "windows-x64", "windows-arm64", "linux-x64", "linux-arm64"} {
		if payload.UpdateAssets[key] == "" {
			t.Fatalf("missing update asset %q: %+v", key, payload.UpdateAssets)
		}
	}
	if payload.UpdateAssetName != payload.UpdateAssets["macos"] {
		t.Fatalf("legacy asset differs from macos: %+v", payload)
	}
}

func TestClientConfigUsesConfiguredAssets(t *testing.T) {
	server := &Server{cfg: &config.Config{
		ClientUpdateAssets: map[string]string{
			"macos":       "custom-macos.pkg",
			"windows-x64": "custom-windows.msi",
		},
	}}
	rec := httptest.NewRecorder()
	server.clientConfig(rec, httptest.NewRequest(http.MethodGet, "/api/client/config", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var payload struct {
		UpdateAssetName string            `json:"update_asset_name"`
		UpdateAssets    map[string]string `json:"update_assets"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.UpdateAssetName != "custom-macos.pkg" || payload.UpdateAssets["windows-x64"] != "custom-windows.msi" {
		t.Fatalf("unexpected config: %+v", payload)
	}
}
