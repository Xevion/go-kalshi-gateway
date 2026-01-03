package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// JSONError writes a JSON error response. Logs encoding failures.
func JSONError(w http.ResponseWriter, logger *slog.Logger, message string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(map[string]string{"error": message}); err != nil {
		logger.Error("failed to encode error response", "error", err)
	}
}

// JSONResponse writes a JSON response with the given status. Logs encoding failures.
func JSONResponse(w http.ResponseWriter, logger *slog.Logger, data any, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		logger.Error("failed to encode response", "error", err)
	}
}

// JSONOk writes a JSON response with status 200 OK. Logs encoding failures.
func JSONOk(w http.ResponseWriter, logger *slog.Logger, data any) {
	JSONResponse(w, logger, data, http.StatusOK)
}
