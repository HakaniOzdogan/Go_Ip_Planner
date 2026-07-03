package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"go-ip-calculator/backend/internal/domain/subnet"
	"go-ip-calculator/backend/internal/repository"
)

type CalculateRequest struct {
	Address       string `json:"address"`
	Mask          string `json:"mask"`
	SecondaryMask string `json:"secondaryMask"`
	SaveHistory   *bool  `json:"saveHistory"`
}

type CalculationResponse struct {
	ID        string                   `json:"id,omitempty"`
	Input     CalculationInputEcho     `json:"input"`
	Result    subnet.CalculationResult `json:"result"`
	CreatedAt string                   `json:"createdAt,omitempty"`
}

type CalculationInputEcho struct {
	Address       string `json:"address"`
	Mask          string `json:"mask"`
	SecondaryMask string `json:"secondaryMask,omitempty"`
}

type HistoryItem struct {
	ID            string `json:"id"`
	Address       string `json:"address"`
	Mask          string `json:"mask"`
	SecondaryMask string `json:"secondaryMask,omitempty"`
	Network       string `json:"network"`
	IsFavorite    bool   `json:"isFavorite"`
	CreatedAt     string `json:"createdAt"`
}

type HistoryListResponse struct {
	Items      []HistoryItem `json:"items"`
	Pagination Pagination    `json:"pagination"`
}

type Pagination struct {
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
	Total  int64 `json:"total"`
}

type FavoriteRequest struct {
	Favorite bool   `json:"favorite"`
	Note     string `json:"note"`
}

type CalculationService struct {
	repo           repository.CalculationRepository
	maxSubnets     int
	historyEnabled bool
}

func NewCalculationService(repo repository.CalculationRepository, maxSubnets int, historyEnabled bool) *CalculationService {
	return &CalculationService{repo: repo, maxSubnets: maxSubnets, historyEnabled: historyEnabled}
}

func (s *CalculationService) Calculate(ctx context.Context, request CalculateRequest) (CalculationResponse, error) {
	result, err := subnet.Calculate(subnet.CalculateInput{
		Address:       request.Address,
		Mask:          request.Mask,
		SecondaryMask: request.SecondaryMask,
	}, s.maxSubnets)
	if err != nil {
		return CalculationResponse{}, err
	}

	response := CalculationResponse{
		Input: CalculationInputEcho{
			Address:       strings.TrimSpace(request.Address),
			Mask:          strings.TrimSpace(request.Mask),
			SecondaryMask: strings.TrimSpace(request.SecondaryMask),
		},
		Result: result,
	}

	saveHistory := s.historyEnabled
	if request.SaveHistory != nil {
		saveHistory = *request.SaveHistory
	}
	if !saveHistory || s.repo == nil {
		return response, nil
	}

	payload, err := json.Marshal(response)
	if err != nil {
		return CalculationResponse{}, err
	}

	calculation := &repository.Calculation{
		ID:            newID("calc"),
		Address:       response.Input.Address,
		Mask:          response.Input.Mask,
		SecondaryMask: response.Input.SecondaryMask,
		Network:       result.Network.CIDR,
		Broadcast:     result.Broadcast.Value,
		HostMin:       result.HostMin.Value,
		HostMax:       result.HostMax.Value,
		HostsPerNet:   result.HostsPerNet,
		ClassName:     result.ClassName,
		IsPrivate:     result.IsPrivate,
		ResultJSON:    payload,
	}

	if err := s.repo.Create(ctx, calculation); err != nil {
		return CalculationResponse{}, err
	}

	response.ID = calculation.ID
	response.CreatedAt = calculation.CreatedAt.UTC().Format(timeFormat)

	payload, err = json.Marshal(response)
	if err == nil {
		calculation.ResultJSON = payload
	}

	return response, nil
}

func (s *CalculationService) List(ctx context.Context, limit, offset int) (HistoryListResponse, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	items, total, err := s.repo.List(ctx, limit, offset)
	if err != nil {
		return HistoryListResponse{}, err
	}

	responseItems := make([]HistoryItem, 0, len(items))
	for _, item := range items {
		responseItems = append(responseItems, HistoryItem{
			ID:            item.ID,
			Address:       item.Address,
			Mask:          item.Mask,
			SecondaryMask: item.SecondaryMask,
			Network:       item.Network,
			IsFavorite:    item.IsFavorite,
			CreatedAt:     item.CreatedAt.UTC().Format(timeFormat),
		})
	}

	return HistoryListResponse{
		Items: responseItems,
		Pagination: Pagination{
			Limit:  limit,
			Offset: offset,
			Total:  total,
		},
	}, nil
}

func (s *CalculationService) FindByID(ctx context.Context, id string) (CalculationResponse, error) {
	item, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return CalculationResponse{}, err
	}

	var response CalculationResponse
	if len(item.ResultJSON) > 0 {
		if err := json.Unmarshal(item.ResultJSON, &response); err == nil {
			response.ID = item.ID
			if response.CreatedAt == "" {
				response.CreatedAt = item.CreatedAt.UTC().Format(timeFormat)
			}
			return response, nil
		}
	}

	return CalculationResponse{
		ID: item.ID,
		Input: CalculationInputEcho{
			Address:       item.Address,
			Mask:          item.Mask,
			SecondaryMask: item.SecondaryMask,
		},
		CreatedAt: item.CreatedAt.UTC().Format(timeFormat),
	}, nil
}

func (s *CalculationService) Delete(ctx context.Context, id string) error {
	return s.repo.Delete(ctx, id)
}

func (s *CalculationService) SetFavorite(ctx context.Context, id string, request FavoriteRequest) error {
	return s.repo.SetFavorite(ctx, id, request.Favorite, request.Note)
}

func (s *CalculationService) Export(ctx context.Context, id, format string) ([]byte, string, string, error) {
	response, err := s.FindByID(ctx, id)
	if err != nil {
		return nil, "", "", err
	}

	var payload []byte
	var contentType string
	var extension string

	switch strings.ToLower(format) {
	case "json", "":
		payload, err = json.MarshalIndent(response, "", "  ")
		contentType = "application/json"
		extension = "json"
	case "csv":
		payload = []byte(exportCSV(response))
		contentType = "text/csv"
		extension = "csv"
	case "txt":
		payload = []byte(exportText(response))
		contentType = "text/plain"
		extension = "txt"
	default:
		return nil, "", "", errors.New("unsupported export format")
	}
	if err != nil {
		return nil, "", "", err
	}

	if s.repo != nil {
		_ = s.repo.CreateExport(ctx, &repository.CalculationExport{
			ID:            newID("exp"),
			CalculationID: id,
			Format:        extension,
		})
	}

	return payload, contentType, extension, nil
}

const timeFormat = "2006-01-02T15:04:05Z07:00"
