package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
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
		ProductName     string `json:"product_name"`
		UpdateAssetName string `json:"update_asset_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.ProductName != "BinERP" || payload.UpdateAssetName != "BinERP-macos-universal.pkg" {
		t.Fatalf("unexpected config: %+v", payload)
	}
}
