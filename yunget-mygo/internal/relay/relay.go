package relay

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type IncomingLink struct {
	URL      string `json:"url"`
	Title    string `json:"title,omitempty"`
	FileName string `json:"fileName,omitempty"`
	Source   string `json:"source,omitempty"`
}

// Server 兼容「云取链接助手 v2.1.0」浏览器扩展的本机 HTTP 中继（默认 127.0.0.1:17890），
// 同时支持开启局域网推送时的 Token 鉴权（0.0.0.0:<port>）。
type Server struct {
	mu         sync.Mutex
	srv        *http.Server
	port       int
	lanEnabled bool
	lanToken   string
	running    bool
	onLink     func(IncomingLink)
}

func NewServer(port int, onLink func(IncomingLink)) *Server {
	return NewServerWithLAN(port, false, "", onLink)
}

func NewServerWithLAN(port int, lanEnabled bool, lanToken string, onLink func(IncomingLink)) *Server {
	if port <= 0 {
		port = 17890
	}
	return &Server{
		port:       port,
		lanEnabled: lanEnabled,
		lanToken:   strings.TrimSpace(lanToken),
		onLink:     onLink,
	}
}

func isLoopbackRemote(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return nil
	}
	mux := http.NewServeMux()
	withCORS := func(w http.ResponseWriter) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-YunGet-Token, Authorization")
	}
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		withCORS(w)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"app":"yunget","version":"3.0.0"}`))
	})
	mux.HandleFunc("/relay", func(w http.ResponseWriter, r *http.Request) {
		withCORS(w)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		// 非本机回环请求走局域网 Token 校验
		if !isLoopbackRemote(r.RemoteAddr) {
			if !s.lanEnabled || s.lanToken == "" {
				http.Error(w, "lan relay disabled", http.StatusForbidden)
				return
			}
			got := strings.TrimSpace(r.Header.Get("X-YunGet-Token"))
			if got == "" {
				auth := strings.TrimSpace(r.Header.Get("Authorization"))
				if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
					got = strings.TrimSpace(auth[7:])
				}
			}
			if got != s.lanToken {
				http.Error(w, "invalid lan token", http.StatusUnauthorized)
				return
			}
		}
		var req IncomingLink
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		req.URL = strings.TrimSpace(req.URL)
		if req.URL == "" {
			http.Error(w, "missing url", http.StatusBadRequest)
			return
		}
		if s.onLink != nil {
			s.onLink(req)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	bindHost := "127.0.0.1"
	if s.lanEnabled {
		bindHost = "0.0.0.0"
	}
	s.srv = &http.Server{
		Addr:              fmt.Sprintf("%s:%d", bindHost, s.port),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	s.running = true
	go func(srv *http.Server) {
		_ = srv.ListenAndServe()
	}(s.srv)
	return nil
}

func (s *Server) Stop() {
	s.mu.Lock()
	srv := s.srv
	s.running = false
	s.srv = nil
	s.mu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
}
