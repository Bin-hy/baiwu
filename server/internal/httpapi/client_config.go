package httpapi

import "net/http"

func (s *Server) clientConfig(w http.ResponseWriter, r *http.Request) {
	assetName := s.cfg.ClientUpdateAssetName
	if assetName == "" {
		assetName = "BinERP-macos-universal.pkg"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"product_name":              "BinERP",
		"update_feed":               s.cfg.ClientUpdateFeed,
		"update_asset_name":         assetName,
		"minimum_supported_version": s.cfg.ClientMinVersion,
	})
}
