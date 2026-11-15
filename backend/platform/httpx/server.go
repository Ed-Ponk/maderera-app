package httpx

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"maderera/backend/platform/httpx/middleware"
)

type Server struct {
	Router *chi.Mux
	server *http.Server
	logger *slog.Logger
}

func NewServer(addr string, logger *slog.Logger) *Server {
	if !strings.Contains(addr, ":") {
		addr = ":" + addr
	}

	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.Recover(logger))
	r.Use(middleware.Logging(logger))

	srv := &http.Server{
		Addr:         addr,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	return &Server{
		Router: r,
		server: srv,
		logger: logger,
	}
}

func (s *Server) Start() error {
	s.logger.Info("servidor http iniciando", slog.String("addr", s.server.Addr))
	return s.server.ListenAndServe()
}
