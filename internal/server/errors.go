// Package server 提供 HTTP JSON API、内嵌静态资源与本地服务防护。
package server

import (
	"encoding/json"
	"net/http"
)

// APIError 是对外的统一错误结构：{code, message, detail}。
type APIError struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }

func newAPIError(status int, code, message, detail string) *APIError {
	return &APIError{Status: status, Code: code, Message: message, Detail: detail}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err *APIError) {
	if err == nil {
		err = newAPIError(http.StatusInternalServerError, "internal_error", "服务器内部错误", "")
	}
	if err.Status == 0 {
		err.Status = http.StatusInternalServerError
	}
	writeJSON(w, err.Status, err)
}
