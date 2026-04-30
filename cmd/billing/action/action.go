package action

import (
	"net/http"
	"time"

	"billing-service/config"
	"billing-service/internal/service"

	log "github.com/sirupsen/logrus"
	"github.com/urfave/cli"
)

var (
	Flags = []cli.Flag{
		cli.StringFlag{
			Name:   "http-addr",
			EnvVar: "HTTP_ADDR",
			Value:  ":8080",
		},
		cli.DurationFlag{
			Name:   "http-read-timeout",
			EnvVar: "HTTP_READ_TIMEOUT",
			Value:  15 * time.Second,
		},
		cli.DurationFlag{
			Name:   "http-write-timeout",
			EnvVar: "HTTP_WRITE_TIMEOUT",
			Value:  15 * time.Second,
		},
		cli.DurationFlag{
			Name:   "http-idle-timeout",
			EnvVar: "HTTP_IDLE_TIMEOUT",
			Value:  120 * time.Second,
		},
		cli.DurationFlag{
			Name:   "http-shutdown-timeout",
			EnvVar: "HTTP_SHUTDOWN_TIMEOUT",
			Value:  5 * time.Second,
		},
		cli.StringFlag{
			Name:   "postgres-dsn",
			EnvVar: "POSTGRES_DSN",
			Value:  "postgres://billing:billing@localhost:5432/billing?sslmode=disable",
		},
		cli.IntFlag{
			Name:   "postgres-max-idle-conns",
			EnvVar: "POSTGRES_MAX_IDLE_CONNS",
			Value:  10,
		},
		cli.IntFlag{
			Name:   "postgres-max-open-conns",
			EnvVar: "POSTGRES_MAX_OPEN_CONNS",
			Value:  20,
		},
		cli.DurationFlag{
			Name:   "postgres-conn-max-lifetime",
			EnvVar: "POSTGRES_CONN_MAX_LIFETIME",
			Value:  50 * time.Minute,
		},
		cli.StringFlag{
			Name:   "monitoring-http-addr",
			EnvVar: "MONITORING_HTTP_ADDR",
			Value:  ":9090",
		},
	}

	Do = func(c *cli.Context) error {
		cfg := &config.Config{
			HTTP: config.HTTP{
				Addr:            c.String("http-addr"),
				ReadTimeout:     c.Duration("http-read-timeout"),
				WriteTimeout:    c.Duration("http-write-timeout"),
				IdleTimeout:     c.Duration("http-idle-timeout"),
				ShutdownTimeout: c.Duration("http-shutdown-timeout"),
			},
			Postgres: config.Postgres{
				DSN:             c.String("postgres-dsn"),
				MaxIdleConns:    c.Int("postgres-max-idle-conns"),
				MaxOpenConns:    c.Int("postgres-max-open-conns"),
				ConnMaxLifetime: c.Duration("postgres-conn-max-lifetime"),
			},
		}

		app, err := service.New(cfg)
		if err != nil {
			return err
		}

		go func() {
			monAddr := c.String("monitoring-http-addr")
			log.Infof("monitoring HTTP server listening on %s", monAddr)
			mux := http.NewServeMux()
			mux.Handle("/metrics", app.PromHandler())
			if err := http.ListenAndServe(monAddr, mux); err != nil {
				log.Fatal("monitoring server: ", err)
			}
		}()

		return app.Run()
	}
)
