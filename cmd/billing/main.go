package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"

	"billing-service/cmd/billing/action"
	"billing-service/info"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	log "github.com/sirupsen/logrus"
	"github.com/urfave/cli"
	"golang.org/x/term"
)

func init() {
	promauto.NewGauge(prometheus.GaugeOpts{
		Namespace: info.Namespace,
		Name:      "application_info",
		Help:      "Information about the application",
		ConstLabels: prometheus.Labels{
			"name":         info.Service,
			"branch":       info.GitBranch,
			"commit":       info.GitCommit,
			"version":      info.AppVersion,
			"release_date": info.ReleaseDate,
		},
	}).Add(1)

	log.SetReportCaller(true)
	callerPrettyfier := func(f *runtime.Frame) (string, string) {
		if parts := strings.SplitAfter(f.File, "billing-service/"); len(parts) > 1 {
			return "", fmt.Sprintf(" %s:%d", parts[1], f.Line)
		}
		return "", fmt.Sprintf(" %s:%d", f.File, f.Line)
	}
	if term.IsTerminal(int(syscall.Stdin)) {
		log.SetFormatter(&log.TextFormatter{
			TimestampFormat:  "2006-01-02 15:04:05",
			CallerPrettyfier: callerPrettyfier,
		})
	} else {
		log.SetFormatter(&log.JSONFormatter{
			TimestampFormat:  "2006-01-02 15:04:05",
			CallerPrettyfier: callerPrettyfier,
		})
	}
}

func main() {
	app := cli.NewApp()
	app.Name = "billing-service"
	app.Usage = "User balance management HTTP service"
	app.Version = fmt.Sprintf("%s (rev[%s] %s %s UTC).",
		info.AppVersion, info.GitCommit, info.GitBranch, info.ReleaseDate)
	app.Action = func(c *cli.Context) error {
		if c.Bool("debug") {
			log.SetLevel(log.DebugLevel)
		}
		return action.Do(c)
	}

	var allFlags []cli.Flag
	allFlags = append(allFlags, action.Flags...)
	allFlags = append(allFlags, cli.BoolFlag{Name: "debug", EnvVar: "DEBUG"})
	app.Flags = allFlags

	if err := app.Run(os.Args); err != nil {
		log.Fatal(err)
	}
}
