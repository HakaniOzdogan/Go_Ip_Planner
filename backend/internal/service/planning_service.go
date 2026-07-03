package service

import (
	"context"

	"go-ip-calculator/backend/internal/domain/subnet"
)

type SuggestPlanRequest struct {
	RequiredHosts uint64 `json:"requiredHosts"`
	BaseNetwork   string `json:"baseNetwork"`
}

type ComparePlansRequest struct {
	Plans []PlanRequest `json:"plans"`
}

type PlanRequest struct {
	Label         string `json:"label"`
	Address       string `json:"address"`
	Mask          string `json:"mask"`
	SecondaryMask string `json:"secondaryMask"`
}

type ComparePlansResponse struct {
	Plans   []PlanSummary  `json:"plans"`
	Summary CompareSummary `json:"summary"`
}

type PlanSummary struct {
	Label            string `json:"label"`
	SubnetCount      int    `json:"subnetCount"`
	HostsPerSubnet   uint64 `json:"hostsPerSubnet"`
	TotalUsableHosts uint64 `json:"totalUsableHosts"`
	Network          string `json:"network"`
}

type CompareSummary struct {
	HighestSubnetCount     string `json:"highestSubnetCount"`
	HighestHostsPerSubnet  string `json:"highestHostsPerSubnet"`
	HighestTotalUsableHost string `json:"highestTotalUsableHost"`
}

type PlanningService struct {
	maxSubnets int
}

func NewPlanningService(maxSubnets int) *PlanningService {
	return &PlanningService{maxSubnets: maxSubnets}
}

func (s *PlanningService) Suggest(ctx context.Context, request SuggestPlanRequest) (subnet.HostSuggestion, error) {
	_ = ctx
	return subnet.SuggestPrefix(request.RequiredHosts, request.BaseNetwork)
}

func (s *PlanningService) Compare(ctx context.Context, request ComparePlansRequest) (ComparePlansResponse, error) {
	_ = ctx
	summaries := make([]PlanSummary, 0, len(request.Plans))
	for _, plan := range request.Plans {
		result, err := subnet.Calculate(subnet.CalculateInput{
			Address:       plan.Address,
			Mask:          plan.Mask,
			SecondaryMask: plan.SecondaryMask,
		}, s.maxSubnets)
		if err != nil {
			return ComparePlansResponse{}, err
		}

		subnetCount := result.SubnetSummary.SubnetCount
		hostsPerSubnet := result.HostsPerNet
		totalHosts := result.HostsPerNet
		if len(result.Subnets) > 0 {
			hostsPerSubnet = result.Subnets[0].HostsPerNet
			totalHosts = result.SubnetSummary.TotalUsableHosts
		}

		summaries = append(summaries, PlanSummary{
			Label:            plan.Label,
			SubnetCount:      subnetCount,
			HostsPerSubnet:   hostsPerSubnet,
			TotalUsableHosts: totalHosts,
			Network:          result.Network.CIDR,
		})
	}

	return ComparePlansResponse{
		Plans:   summaries,
		Summary: compareSummary(summaries),
	}, nil
}

func compareSummary(plans []PlanSummary) CompareSummary {
	var summary CompareSummary
	var maxSubnetCount int
	var maxHostsPerSubnet uint64
	var maxTotalHosts uint64
	for _, plan := range plans {
		if plan.SubnetCount >= maxSubnetCount {
			maxSubnetCount = plan.SubnetCount
			summary.HighestSubnetCount = plan.Label
		}
		if plan.HostsPerSubnet >= maxHostsPerSubnet {
			maxHostsPerSubnet = plan.HostsPerSubnet
			summary.HighestHostsPerSubnet = plan.Label
		}
		if plan.TotalUsableHosts >= maxTotalHosts {
			maxTotalHosts = plan.TotalUsableHosts
			summary.HighestTotalUsableHost = plan.Label
		}
	}
	return summary
}
