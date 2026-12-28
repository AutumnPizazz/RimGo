package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"net/url"
	"strings"
)

func randomToken() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

// allowedHosts 返回允许的 Host 值集合，防止 DNS rebinding。
func (s *Server) isAllowedHost(host string) bool {
	if host == "" {
		return false
	}
	h, port, err := net.SplitHostPort(host)
	if err != nil {
		// 没有端口时按默认端口比较
		h = host
		port = ""
	}
	h = strings.ToLower(strings.Trim(h, "[]"))
	if h != "127.0.0.1" && h != "localhost" && h != "::1" {
		return false
	}
	// 只要 Host 是环回地址即可；端口必须与当前监听端口一致（若已知）。
	if s.port > 0 && port != s.portString() {
		return false
	}
	if s.port == 0 && port == "" {
		// 端口尚未确定时允许带端口的环回请求
		return false
	}
	return true
}

func (s *Server) portString() string {
	if s.port <= 0 {
		return "0"
	}
	return itoa(s.port)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// isAllowedOrigin 检查 Origin 或 Referer 是否同端口同源。
func (s *Server) isAllowedOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		origin = r.Header.Get("Referer")
	}
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := u.Host
	if !s.isAllowedHost(host) {
		return false
	}
	return u.Scheme == "http"
}

// checkWriteRequest 对所有修改类请求做 Content-Type、Origin/Referer 与 token 校验。
func (s *Server) checkWriteRequest(r *http.Request) *APIError {
	ct := r.Header.Get("Content-Type")
	if i := strings.Index(ct, ";"); i >= 0 {
		ct = ct[:i]
	}
	if !strings.EqualFold(strings.TrimSpace(ct), "application/json") {
		return newAPIError(http.StatusUnsupportedMediaType, "invalid_content_type", "修改类请求必须使用 application/json", "")
	}
	if !s.isAllowedOrigin(r) {
		return newAPIError(http.StatusForbidden, "invalid_origin", "请求来源不被允许", "缺少合法的 Origin 或 Referer")
	}
	token := r.Header.Get("X-Token")
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) != 1 {
		return newAPIError(http.StatusForbidden, "invalid_token", "缺少有效的访问令牌", "")
	}
	return nil
}

// guard 包裹处理器，统一执行 Host 检查；写请求再执行 checkWriteRequest。
func (s *Server) guard(next http.HandlerFunc, write bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.isAllowedHost(r.Host) {
			writeError(w, newAPIError(http.StatusForbidden, "invalid_host", "不允许的 Host", r.Host))
			return
		}
		if write && r.Method != http.MethodGet {
			if apiErr := s.checkWriteRequest(r); apiErr != nil {
				writeError(w, apiErr)
				return
			}
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		next(w, r)
	}
}
