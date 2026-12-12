// Package server is Refuel's HTTP layer: auth (Portal header), JSON API, static front end.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"refuel/internal/store"
)

type Config struct {
	Listen    string
	DataDir   string
	DevUser   string // if set, used when X-Portal-User is missing (local dev only)
	TrustAny  bool   // accept the header from any peer (tests); default loopback only
	Web       fs.FS
	NtfyURL   string
	NtfyToken string
	NtfyTopic string
}

type Server struct {
	cfg Config
	db  *store.DB
	mux http.Handler
}

type ctxKey int

const userKey ctxKey = 1

func New(cfg Config, db *store.DB) *Server {
	s := &Server{cfg: cfg, db: db}
	r := chi.NewRouter()
	r.Use(recoverer)
	r.Get("/healthz", s.healthz)
	r.Route("/api", func(r chi.Router) {
		r.Use(s.requireUser)
		r.Use(jsonLimit)
		s.routes(r)
	})
	r.NotFound(s.static)
	s.mux = r
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.db.PingContext(ctx); err != nil {
		http.Error(w, "db: "+err.Error(), http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte("ok\n"))
}

// requireUser trusts X-Portal-User only from a loopback peer (Caddy on the host network).
// Caddy strips any client-supplied copy before forward_auth adds Portal's.
func (s *Server) requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := strings.TrimSpace(r.Header.Get("X-Portal-User"))
		if user != "" && !s.cfg.TrustAny && !loopbackPeer(r.RemoteAddr) {
			user = ""
		}
		if user == "" && s.cfg.DevUser != "" && loopbackPeer(r.RemoteAddr) {
			user = s.cfg.DevUser
		}
		if user == "" {
			writeErr(w, http.StatusUnauthorized, "Sign in through Portal (http://exp.lab).")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, user)))
	})
}

func loopbackPeer(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func userOf(r *http.Request) string { v, _ := r.Context().Value(userKey).(string); return v }

func jsonLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
		}
		next.ServeHTTP(w, r)
	})
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				log.Printf("panic %s %s: %v", r.Method, r.URL.Path, v)
				writeErr(w, http.StatusInternalServerError, "Something went wrong on the server.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// static serves the embedded SPA: real files with long caching for hashed assets,
// index.html (no-cache) for every other path.
func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Web == nil || strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if p != "" && p != "index.html" {
		if f, err := s.cfg.Web.Open(p); err == nil {
			st, _ := f.Stat()
			f.Close()
			if st != nil && !st.IsDir() {
				if strings.HasPrefix(p, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					w.Header().Set("Cache-Control", "public, max-age=86400")
				}
				http.ServeFileFS(w, r, s.cfg.Web, p)
				return
			}
		}
		if strings.Contains(path.Base(p), ".") {
			http.NotFound(w, r)
			return
		}
	}
	b, err := fs.ReadFile(s.cfg.Web, "index.html")
	if err != nil {
		http.Error(w, "front end not built", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(b)
}

// ---- JSON helpers ----

type apiError struct {
	Error string `json:"error"`
	Field string `json:"field,omitempty"`
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, apiError{Error: msg})
}

type fieldErr struct{ field, msg string }

func (e fieldErr) Error() string { return e.msg }

func writeFieldErr(w http.ResponseWriter, err error) {
	var fe fieldErr
	if errors.As(err, &fe) {
		writeJSON(w, http.StatusBadRequest, apiError{Error: fe.msg, Field: fe.field})
		return
	}
	writeErr(w, http.StatusBadRequest, err.Error())
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		return errors.New("Invalid JSON body.")
	}
	return nil
}
