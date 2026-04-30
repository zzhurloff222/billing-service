package service

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"billing-service/config"
	"billing-service/internal/migrate"

	"github.com/go-chi/chi/v5"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	log "github.com/sirupsen/logrus"
)

type Service struct {
	conn    *sqlx.DB
	mux     *chi.Mux
	signals chan os.Signal
	conf    *config.Config
}

func New(cfg *config.Config) (_ *Service, err error) {
	srv := &Service{
		mux:     chi.NewRouter(),
		signals: make(chan os.Signal, 1),
		conf:    cfg,
	}

	if srv.conn, err = sqlx.Open("postgres", cfg.Postgres.DSN); err != nil {
		return nil, fmt.Errorf("opening postgres connection: %w", err)
	}
	srv.conn.SetMaxIdleConns(cfg.Postgres.MaxIdleConns)
	srv.conn.SetMaxOpenConns(cfg.Postgres.MaxOpenConns)
	srv.conn.SetConnMaxLifetime(cfg.Postgres.ConnMaxLifetime)

	if err = srv.conn.Ping(); err != nil {
		return nil, fmt.Errorf("postgres ping: %w", err)
	}

	log.Info("running database migrations...")
	if err = migrate.Up(srv.conn.DB); err != nil {
		return nil, fmt.Errorf("migrations: %w", err)
	}
	log.Info("migrations done")

	srv.route()
	go srv.ping()

	return srv, nil
}

func (srv *Service) ping() {
	for range time.Tick(time.Minute) {
		if err := srv.conn.Ping(); err != nil {
			log.Warnf("database ping error: %v", err)
		}
	}
}

func (srv *Service) Run() error {
	server := &http.Server{
		Addr:         srv.conf.HTTP.Addr,
		Handler:      srv.mux,
		ReadTimeout:  srv.conf.HTTP.ReadTimeout,
		WriteTimeout: srv.conf.HTTP.WriteTimeout,
		IdleTimeout:  srv.conf.HTTP.IdleTimeout,
	}

	serverErrors := make(chan error, 1)
	go func() {
		log.Infof("HTTP server listening on %s", srv.conf.HTTP.Addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			serverErrors <- fmt.Errorf("server error: %w", err)
		}
	}()

	signal.Notify(srv.signals, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErrors:
		return fmt.Errorf("server failed: %w", err)
	case sig := <-srv.signals:
		log.Infof("received signal: %s, starting graceful shutdown", sig)

		ctx, cancel := context.WithTimeout(context.Background(), srv.conf.HTTP.ShutdownTimeout)
		defer cancel()

		if err := server.Shutdown(ctx); err != nil {
			log.Warnf("graceful shutdown timeout exceeded: %v", err)
			return fmt.Errorf("shutdown error: %w", err)
		}

		log.Info("graceful shutdown completed")
		return nil
	}
}
