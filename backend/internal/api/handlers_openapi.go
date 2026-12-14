package api

import (
	"net/http"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/openapi"
)

func (s *Server) handleOpenAPIYAML(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(openapi.SpecYAML)
}

func (s *Server) handleOpenAPIJSON(w http.ResponseWriter, r *http.Request) {
	raw, err := openapi.SpecJSON()
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "openapi_error", "Failed to render OpenAPI JSON")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}
