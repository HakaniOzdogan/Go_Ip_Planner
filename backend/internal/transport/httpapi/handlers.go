package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"go-ip-calculator/backend/internal/service"
)

func (r *Router) createCalculation(w http.ResponseWriter, req *http.Request) {
	var input service.CalculateRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.CalculationService.Calculate(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, response)
}

func (r *Router) listCalculations(w http.ResponseWriter, req *http.Request) {
	limit := intQuery(req, "limit", 20)
	offset := intQuery(req, "offset", 0)

	response, err := r.deps.CalculationService.List(req.Context(), limit, offset)
	if err != nil {
		handleError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, response)
}

func (r *Router) calculationByID(w http.ResponseWriter, req *http.Request, tail string) {
	parts := strings.Split(tail, "/")
	id := parts[0]

	if id == "" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Calculation not found.", nil)
		return
	}

	if len(parts) == 2 && parts[1] == "export" && req.Method == http.MethodGet {
		r.exportCalculation(w, req, id)
		return
	}

	if len(parts) != 1 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Endpoint not found.", nil)
		return
	}

	switch req.Method {
	case http.MethodGet:
		response, err := r.deps.CalculationService.FindByID(req.Context(), id)
		if err != nil {
			handleError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, response)
	case http.MethodDelete:
		if err := r.deps.CalculationService.Delete(req.Context(), id); err != nil {
			handleError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case http.MethodPatch:
		var input service.FavoriteRequest
		if err := readJSON(req, &input); err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
			return
		}
		if err := r.deps.CalculationService.SetFavorite(req.Context(), id, input); err != nil {
			handleError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed.", nil)
	}
}

func (r *Router) exportCalculation(w http.ResponseWriter, req *http.Request, id string) {
	format := req.URL.Query().Get("format")
	payload, contentType, extension, err := r.deps.CalculationService.Export(req.Context(), id, format)
	if err != nil {
		handleError(w, err)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", id+"."+extension))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

func (r *Router) suggestPlan(w http.ResponseWriter, req *http.Request) {
	var input service.SuggestPlanRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.PlanningService.Suggest(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (r *Router) comparePlans(w http.ResponseWriter, req *http.Request) {
	var input service.ComparePlansRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.PlanningService.Compare(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (r *Router) checkPort(w http.ResponseWriter, req *http.Request) {
	var input service.PortCheckRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.PortCheckService.CheckPort(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (r *Router) scanPorts(w http.ResponseWriter, req *http.Request) {
	var input service.PortScanRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.PortCheckService.ScanPorts(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (r *Router) scanNetwork(w http.ResponseWriter, req *http.Request) {
	var input service.NetworkScanRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.NetworkScanService.ScanNetwork(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func intQuery(req *http.Request, key string, fallback int) int {
	value := strings.TrimSpace(req.URL.Query().Get(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
