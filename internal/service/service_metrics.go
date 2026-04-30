package service

import (
	"database/sql"
	"net/http"

	"billing-service/info"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var promDBPool = promauto.NewGaugeVec(prometheus.GaugeOpts{
	Namespace: info.Namespace,
	Name:      "db_pool",
	Help:      "The DB pool status.",
	ConstLabels: prometheus.Labels{
		"service": info.Service,
	},
}, []string{"db", "status"})

func (srv *Service) PromHandler() http.Handler {
	handler := promhttp.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for db, stats := range map[string]sql.DBStats{
			"billing": srv.conn.Stats(),
		} {
			promDBPool.WithLabelValues(db, "max_open_connections").Set(float64(stats.MaxOpenConnections))
			promDBPool.WithLabelValues(db, "idle").Set(float64(stats.Idle))
			promDBPool.WithLabelValues(db, "in_use").Set(float64(stats.InUse))
		}
		handler.ServeHTTP(w, r)
	})
}
