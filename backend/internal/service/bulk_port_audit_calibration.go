package service

import (
	"context"
	"errors"
	"sync"
	"time"

	"go-ip-calculator/backend/internal/domain/subnet"
)

// Calibration measures a real target instead of guessing: it dials a
// sample of ports to learn the target's actual round-trip time (so the
// recommended dial timeout is never shorter than what a genuinely open —
// just slow-to-answer — port needs to respond), then ramps the per-target
// rate up in steps to find where the target starts showing signs of
// overload, backing off to a safe margin below that point. This is
// deliberately more aggressive/visible traffic than the steady low-rate
// scanning this feature otherwise defaults to — see BulkPortAuditInfo.vue.
const (
	calibrationRTTProbeTimeout      = 1500 * time.Millisecond
	calibrationRTTSampleSize        = 8
	calibrationRampStartRate        = 5.0
	calibrationRampMaxSteps         = 6 // 5,10,20,40,80,160 (clamped to maxTargetPortsPerSecond)
	calibrationStepPortCount        = 20
	calibrationDegradationThreshold = 0.20 // +20 percentage points of filtered results over baseline = back off
	calibrationTimeoutMargin        = 1.5
	calibrationRateBackoff          = 0.8

	// calibrationStepBudget bounds one ramp step's wall-clock time — the
	// step's dial loop is sequential/blocking (unlike the main scan's
	// async model), so against a heavily-filtered target every dial can
	// burn the full timeout regardless of the rate being tested. Without
	// this cap, a fully-filtered target would make calibration take
	// minutes instead of the "a few tens of seconds" this feature
	// promises; the step just ends early with fewer samples instead.
	calibrationStepBudget = 3 * time.Second
)

type CalibrationTargetResult struct {
	IP                       string  `json:"ip"`
	DeviceName               string  `json:"deviceName"`
	IsDomestic               bool    `json:"isDomestic"`
	RecommendedDialTimeoutMs int     `json:"recommendedDialTimeoutMs"`
	TimeoutCalibrated        bool    `json:"timeoutCalibrated"` // false = no definitive response seen at all; fell back to the existing default
	RecommendedRatePerSecond float64 `json:"recommendedRatePerSecond"`
	SampleOpenPorts          []int   `json:"sampleOpenPorts"` // opportunistic — ports found open during calibration itself
}

type CalibrationSummary struct {
	Targets                               []CalibrationTargetResult `json:"targets"`
	RecommendedDialTimeoutDomesticMs      int                       `json:"recommendedDialTimeoutDomesticMs"`
	RecommendedDialTimeoutInternationalMs int                       `json:"recommendedDialTimeoutInternationalMs"`
	RecommendedTargetRateLimit            float64                   `json:"recommendedTargetRateLimit"`
}

// CalibrationEvent is one message of a running calibration's stream —
// the same "started/progress/result/done/stopped/error" shape
// BulkAuditEvent uses, kept as its own type since the payloads differ.
type CalibrationEvent struct {
	Type        string                   `json:"type"` // "started" | "target_progress" | "target_result" | "done" | "stopped" | "error"
	TargetIndex int                      `json:"targetIndex,omitempty"`
	TargetCount int                      `json:"targetCount,omitempty"`
	IP          string                   `json:"ip,omitempty"`
	Phase       string                   `json:"phase,omitempty"` // "rtt" | "ramp"
	Step        int                      `json:"step,omitempty"`
	Result      *CalibrationTargetResult `json:"result,omitempty"`
	Summary     *CalibrationSummary      `json:"summary,omitempty"`
	Code        string                   `json:"code,omitempty"`
	Message     string                   `json:"message,omitempty"`
}

// CreateCalibrationJob validates the device list and stashes it under a
// fresh ID — same "register via POST, run via GET+SSE" split CreateJob
// uses, and for the same reason (a device list can be too large for a GET
// query string).
func (s *BulkPortAuditService) CreateCalibrationJob(devices []AuditDevice) (jobID string, targetCount int, err error) {
	targets, err := flattenAuditTargets(devices)
	if err != nil {
		return "", 0, err
	}
	if len(targets) == 0 {
		return "", 0, subnet.CodeError{Code: "INVALID_HOST", Err: errors.New("at least one IP address is required")}
	}
	if len(targets) > maxAuditTargets {
		return "", 0, subnet.CodeError{Code: "TOO_MANY_TARGETS", Err: errors.New("too many target IP addresses")}
	}

	id, err := newAuditJobID()
	if err != nil {
		return "", 0, err
	}

	s.mu.Lock()
	s.calibrationJobs[id] = devices
	s.mu.Unlock()

	return id, len(targets), nil
}

// RunCalibration measures every target concurrently (same "one goroutine
// per target, all running at once" shape as runLocalAudit) and streams
// each target's result as it finishes, then a final aggregate summary.
func (s *BulkPortAuditService) RunCalibration(ctx context.Context, jobID string, events chan<- CalibrationEvent) error {
	s.mu.Lock()
	devices, ok := s.calibrationJobs[jobID]
	if ok {
		delete(s.calibrationJobs, jobID)
	}
	s.mu.Unlock()
	if !ok {
		return subnet.CodeError{Code: "JOB_NOT_FOUND", Err: errors.New("calibration job not found")}
	}

	targets, err := flattenAuditTargets(devices)
	if err != nil {
		return err
	}

	events <- CalibrationEvent{Type: "started", TargetCount: len(targets)}

	results := make([]CalibrationTargetResult, len(targets))
	var wg sync.WaitGroup
	for i, target := range targets {
		wg.Add(1)
		go func(i int, target auditTarget) {
			defer wg.Done()
			result := calibrateTarget(ctx, target, func(phase string, step int) {
				events <- CalibrationEvent{Type: "target_progress", TargetIndex: i, TargetCount: len(targets), IP: target.ip, Phase: phase, Step: step}
			})
			results[i] = result
			events <- CalibrationEvent{Type: "target_result", TargetIndex: i, TargetCount: len(targets), IP: target.ip, Result: &result}
		}(i, target)
	}
	wg.Wait()

	if ctx.Err() != nil {
		events <- CalibrationEvent{Type: "stopped"}
		return nil
	}

	summary := buildCalibrationSummary(results)
	events <- CalibrationEvent{Type: "done", Summary: &summary}
	return nil
}

// calibrationSamplePorts is a fixed pool used only for measurement — it's
// deliberately independent of whatever port scope the user picks for the
// real scan later, cycled through (via nextPort, below) across both
// calibration phases.
func calibrationSamplePorts() []int {
	ports := make([]int, 0, 40)
	ports = append(ports, wellKnownAuditPorts[:30]...)
	for p := 40000; p < 40010; p++ {
		ports = append(ports, p)
	}
	return ports
}

// calibrateTarget runs the two-phase measurement described at the top of
// this file against one target and returns what it learned. progress is
// called as each phase/step advances, for the caller to turn into SSE
// events.
func calibrateTarget(ctx context.Context, target auditTarget, progress func(phase string, step int)) CalibrationTargetResult {
	result := CalibrationTargetResult{IP: target.ip, DeviceName: target.deviceName, IsDomestic: target.isDomestic}

	samplePorts := calibrationSamplePorts()
	portIdx := 0
	nextPort := func() int {
		p := samplePorts[portIdx%len(samplePorts)]
		portIdx++
		return p
	}

	// Phase 1: RTT probing. Only dials that come back with a DEFINITIVE
	// result (open, or refused/closed) are timed — a filtered (no
	// response) dial just burns the full probe timeout and says nothing
	// about real network latency, so it's excluded from the RTT sample.
	var definitiveTimes []time.Duration
	var openPorts []int
	baselineTotal := 0
	baselineFiltered := 0
	for i := 0; i < calibrationRTTSampleSize; i++ {
		if ctx.Err() != nil {
			break
		}
		progress("rtt", i+1)
		port := nextPort()
		start := time.Now()
		status := dialPort(ctx, calibrationRTTProbeTimeout, target.ip, port)
		elapsed := time.Since(start)
		baselineTotal++
		if status == "filtered" {
			baselineFiltered++
			continue
		}
		definitiveTimes = append(definitiveTimes, elapsed)
		if status == "open" {
			openPorts = append(openPorts, port)
		}
	}

	if len(definitiveTimes) == 0 {
		// No response at all, ever — nothing to calibrate from. Fall back
		// to the existing static default rather than guessing.
		result.TimeoutCalibrated = false
		if target.isDomestic {
			result.RecommendedDialTimeoutMs = defaultDialTimeoutDomesticMs
		} else {
			result.RecommendedDialTimeoutMs = defaultDialTimeoutInternationalMs
		}
	} else {
		maxTime := definitiveTimes[0]
		for _, t := range definitiveTimes[1:] {
			if t > maxTime {
				maxTime = t
			}
		}
		recommended := int(float64(maxTime.Milliseconds()) * calibrationTimeoutMargin)
		if recommended < minAuditDialTimeoutMs {
			recommended = minAuditDialTimeoutMs
		} else if recommended > maxAuditDialTimeoutMs {
			recommended = maxAuditDialTimeoutMs
		}
		result.RecommendedDialTimeoutMs = recommended
		result.TimeoutCalibrated = true
	}

	baselineFilteredRatio := 0.0
	if baselineTotal > 0 {
		baselineFilteredRatio = float64(baselineFiltered) / float64(baselineTotal)
	}

	// Phase 2: rate ramp. Each step holds a fixed rate for a short burst;
	// if the filtered-result ratio jumps well above the phase-1 baseline,
	// that's read as the target (or path) starting to struggle, and the
	// ramp stops — the last step that looked normal, backed off by
	// calibrationRateBackoff, becomes the recommendation.
	dialTimeout := time.Duration(result.RecommendedDialTimeoutMs) * time.Millisecond
	rate := calibrationRampStartRate
	lastGoodRate := rate
	for step := 0; step < calibrationRampMaxSteps; step++ {
		if ctx.Err() != nil {
			break
		}
		progress("ramp", step+1)
		if rate > maxTargetPortsPerSecond {
			rate = maxTargetPortsPerSecond
		}
		interval := time.Duration(float64(time.Second) / rate)

		stepStart := time.Now()
		filteredCount := 0
		attempted := 0
		for i := 0; i < calibrationStepPortCount; i++ {
			if ctx.Err() != nil || time.Since(stepStart) > calibrationStepBudget {
				break
			}
			port := nextPort()
			start := time.Now()
			status := dialPort(ctx, dialTimeout, target.ip, port)
			attempted++
			if status == "filtered" {
				filteredCount++
			} else if status == "open" {
				openPorts = append(openPorts, port)
			}
			if remaining := interval - time.Since(start); remaining > 0 {
				select {
				case <-ctx.Done():
				case <-time.After(remaining):
				}
			}
		}
		if attempted == 0 {
			break
		}

		stepFilteredRatio := float64(filteredCount) / float64(attempted)
		if stepFilteredRatio-baselineFilteredRatio > calibrationDegradationThreshold {
			break // degradation at this rate — lastGoodRate (previous step) stands
		}
		lastGoodRate = rate
		if rate >= maxTargetPortsPerSecond {
			break
		}
		rate *= 2
	}

	result.RecommendedRatePerSecond = lastGoodRate * calibrationRateBackoff
	if result.RecommendedRatePerSecond < 0.1 {
		result.RecommendedRatePerSecond = 0.1
	}
	result.SampleOpenPorts = dedupeInts(openPorts)

	return result
}

// dedupeInts removes duplicates without sorting-away the original order —
// calibrationSamplePorts' small pool gets cycled through more than once
// across phases, so the same open port can otherwise show up several times.
func dedupeInts(values []int) []int {
	seen := make(map[int]bool, len(values))
	out := make([]int, 0, len(values))
	for _, v := range values {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func buildCalibrationSummary(results []CalibrationTargetResult) CalibrationSummary {
	summary := CalibrationSummary{Targets: results}
	domesticMax := 0
	intlMax := 0
	minRate := maxTargetPortsPerSecond
	for _, r := range results {
		if r.IsDomestic {
			if r.RecommendedDialTimeoutMs > domesticMax {
				domesticMax = r.RecommendedDialTimeoutMs
			}
		} else {
			if r.RecommendedDialTimeoutMs > intlMax {
				intlMax = r.RecommendedDialTimeoutMs
			}
		}
		if r.RecommendedRatePerSecond < minRate {
			minRate = r.RecommendedRatePerSecond
		}
	}
	if domesticMax == 0 {
		domesticMax = defaultDialTimeoutDomesticMs
	}
	if intlMax == 0 {
		intlMax = defaultDialTimeoutInternationalMs
	}
	summary.RecommendedDialTimeoutDomesticMs = domesticMax
	summary.RecommendedDialTimeoutInternationalMs = intlMax
	summary.RecommendedTargetRateLimit = minRate
	return summary
}
