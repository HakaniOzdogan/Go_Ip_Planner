package httpapi

import (
	"net/http"
	"strings"

	"go-ip-calculator/backend/internal/service"
)

type Dependencies struct {
	CalculationService *service.CalculationService
	PlanningService    *service.PlanningService
	PortCheckService   *service.PortCheckService
	NetworkScanService *service.NetworkScanService
	AllowedOrigins     []string
}

type Router struct {
	deps Dependencies
}

func NewRouter(deps Dependencies) http.Handler {
	router := &Router{deps: deps}
	return router.withMiddleware()
}

func (r *Router) withMiddleware() http.Handler {
	return recoverMiddleware(corsMiddleware(r.deps.AllowedOrigins, http.HandlerFunc(r.ServeHTTP)))
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	path := strings.TrimSuffix(req.URL.Path, "/")
	if path == "" {
		path = "/"
	}

	if req.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if path == "/healthz" && req.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}

	if path == "/api/v1/ip-calculations" {
		switch req.Method {
		case http.MethodPost:
			r.createCalculation(w, req)
		case http.MethodGet:
			r.listCalculations(w, req)
		default:
			writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed.", nil)
		}
		return
	}

	if strings.HasPrefix(path, "/api/v1/ip-calculations/") {
		r.calculationByID(w, req, strings.TrimPrefix(path, "/api/v1/ip-calculations/"))
		return
	}

	if path == "/api/v1/ip-plans/suggest" && req.Method == http.MethodPost {
		r.suggestPlan(w, req)
		return
	}

	if path == "/api/v1/ip-plans/compare" && req.Method == http.MethodPost {
		r.comparePlans(w, req)
		return
	}

	if path == "/api/v1/port-check" && req.Method == http.MethodPost {
		r.checkPort(w, req)
		return
	}

	if path == "/api/v1/port-scan" && req.Method == http.MethodPost {
		r.scanPorts(w, req)
		return
	}

	if path == "/api/v1/network-scan" && req.Method == http.MethodPost {
		r.scanNetwork(w, req)
		return
	}

	writeError(w, http.StatusNotFound, "NOT_FOUND", "Endpoint not found.", nil)
}
