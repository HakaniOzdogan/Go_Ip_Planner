package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-ip-calculator/backend/internal/service"
)

func TestCreateCalculationEndpoint(t *testing.T) {
	router := testRouter()

	body := bytes.NewBufferString(`{"address":"192.168.0.1","mask":"24","secondaryMask":"26","saveHistory":false}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/ip-calculations", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status got %d, body %s", rec.Code, rec.Body.String())
	}

	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	result := payload["result"].(map[string]any)
	network := result["network"].(map[string]any)
	if network["cidr"] != "192.168.0.0/24" {
		t.Fatalf("network got %v", network["cidr"])
	}

	summary := result["subnetSummary"].(map[string]any)
	if summary["subnetCount"] != float64(4) {
		t.Fatalf("subnet count got %v", summary["subnetCount"])
	}
}

func TestCreateCalculationEndpointInvalidMask(t *testing.T) {
	router := testRouter()

	body := bytes.NewBufferString(`{"address":"192.168.0.1","mask":"255.0.255.0"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/ip-calculations", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status got %d, body %s", rec.Code, rec.Body.String())
	}
}

func TestSuggestPlanEndpoint(t *testing.T) {
	router := testRouter()

	body := bytes.NewBufferString(`{"requiredHosts":50,"baseNetwork":"192.168.0.0/24"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/ip-plans/suggest", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status got %d, body %s", rec.Code, rec.Body.String())
	}

	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload["suggestedPrefix"] != float64(26) {
		t.Fatalf("suggestedPrefix got %v", payload["suggestedPrefix"])
	}
}

func testRouter() http.Handler {
	return NewRouter(Dependencies{
		CalculationService: service.NewCalculationService(nil, 1024, false),
		PlanningService:    service.NewPlanningService(1024),
		AllowedOrigins:     []string{"*"},
	})
}
