package httpapi

import (
	"net/http"

	"github.com/binhy/binerp/server/internal/config"
)

func (s *Server) clientConfig(w http.ResponseWriter, r *http.Request) {
	assets := s.cfg.ClientUpdateAssets
	if len(assets) == 0 {
		assets = config.DefaultClientUpdateAssets()
	}
	updateAssets := make(map[string]string, len(assets))
	for key, value := range assets {
		updateAssets[key] = value
	}
	assetName := updateAssets["macos"]
	if assetName == "" {
		assetName = s.cfg.ClientUpdateAssetName
	}
	if assetName == "" {
		assetName = "BinERP-macos-universal.pkg"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"product_name":              "百务",
		"update_feed":               s.cfg.ClientUpdateFeed,
		"update_asset_name":         assetName,
		"update_assets":             updateAssets,
		"minimum_supported_version": s.cfg.ClientMinVersion,
	})
}
