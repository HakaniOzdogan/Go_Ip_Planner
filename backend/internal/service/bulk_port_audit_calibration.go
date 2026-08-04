package service

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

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
	// calibrationRampMaxSteps bounds how many times the rate can double —
	// there's no fixed rate ceiling to stop at instead (see the note on
	// defaultTargetPortsPerSecond): the ramp keeps going, purely driven by
	// the degradation signal, until either it finds real degradation or
	// runs out of steps. 12 steps from 5 reaches over 20000/s, which is
	// far beyond anything a real target would tolerate without
	// degrading — this is just a loop-termination safety valve, not a
	// meaningful ceiling.
	calibrationRampMaxSteps         = 12
	calibrationStepPortCount        = 20
	calibrationDegradationThreshold = 0.20 // +20 percentage points of filtered results over baseline = back off
	// calibrationLatencyDegradationFactor is the other degradation signal:
	// connect()-level probing usually shows real overload as slower
	// responses long before it shows up as more filtered results, so a
	// step whose average definitive-response time grows past this
	// multiple of the phase-1 baseline is treated as degraded too.
	calibrationLatencyDegradationFactor = 2.0
	calibrationTimeoutMargin            = 1.5
	calibrationRateBackoff              = 0.8

	// calibrationRefinementMinGap is where the binary-search refinement
	// (phase 2b) between a known-good and known-degraded rate stops —
	// once the gap between them is this small, narrowing further
	// wouldn't meaningfully change the recommendation.
	calibrationRefinementMinGap = 2.0

	// calibrationStepBudget bounds one ramp step's wall-clock time — the
	// step's dial loop is sequential/blocking (unlike the main scan's
	// async model), so against a heavily-filtered target every dial can
	// burn the full timeout regardless of the rate being tested. Without
	// this cap, a fully-filtered target would make calibration take
	// minutes instead of the "a few tens of seconds" this feature
	// promises; the step just ends early with fewer samples instead.
	calibrationStepBudget = 3 * time.Second

	// calibrationPerTargetDeadline is the hard ceiling on one target's
	// whole calibration (RTT probing + coarse ramp + refinement
	// combined). Each phase already bounds itself individually, but
	// against a heavily-firewalled real target those bounds can still add
	// up to well more than a "few tens of seconds" — this guarantees the
	// run always finishes with whatever it managed to measure.
	calibrationPerTargetDeadline = 60 * time.Second
)

// calibrationProbeFunc is the single primitive calibrateTarget's RTT/ramp
// math is built on: "dial this port, tell me how it went and how long the
// dial itself took". localCalibrationProbe (below) implements it by
// dialing straight from this process; newRemoteCalibrationProber
// (remote_calibration_ssh.go) implements it by asking a persistent script
// on an SSH-connected server to do the dial instead — calibrateTarget's own
// logic never has to know or care which one it was handed.
type calibrationProbeFunc func(ctx context.Context, timeout time.Duration, ip string, port int) (status string, elapsed time.Duration)

func localCalibrationProbe(ctx context.Context, timeout time.Duration, ip string, port int) (string, time.Duration) {
	start := time.Now()
	status := dialPort(ctx, timeout, ip, port)
	return status, time.Since(start)
}

type CalibrationTargetResult struct {
	IP                       string  `json:"ip"`
	DeviceName               string  `json:"deviceName"`
	IsDomestic               bool    `json:"isDomestic"`
	RecommendedDialTimeoutMs int     `json:"recommendedDialTimeoutMs"`
	TimeoutCalibrated        bool    `json:"timeoutCalibrated"` // false = no definitive response seen at all; fell back to the existing default
	RecommendedRatePerSecond float64 `json:"recommendedRatePerSecond"`
	SampleOpenPorts          []int   `json:"sampleOpenPorts"` // opportunistic — ports found open during calibration itself
	// Source is "local" or "remote" — which path this particular
	// measurement was taken over. Under "dual" origin a single IP produces
	// TWO of these (one per path, run concurrently — see pathsForOrigin in
	// RunCalibration), since the real dual scan hits it from both sides
	// and each side can tolerate a different rate.
	Source string `json:"source"`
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
	// Source is "local" or "remote" — which path this progress/result
	// belongs to. Only set on "target_progress"/"target_result" events; a
	// single IP can be measured over both paths at once under "dual"
	// origin, so the frontend needs this to keep the two live ramps
	// (one per path) visually separate instead of interleaving them.
	Source      string                   `json:"source,omitempty"`
	Phase       string                   `json:"phase,omitempty"` // "rtt" | "ramp" | "refine"
	Step        int                      `json:"step,omitempty"`
	// Rate/Degraded are only meaningful for "ramp"/"refine" steps (the
	// rate/sec that step just tested, and whether it came back looking
	// degraded) — left at their zero value for "rtt" steps. Not
	// omitempty: a "false" (passed) result is a real, reportable value,
	// not an absence of one.
	Rate        float64                  `json:"rate"`
	Degraded    bool                     `json:"degraded"`
	Result      *CalibrationTargetResult `json:"result,omitempty"`
	Summary     *CalibrationSummary      `json:"summary,omitempty"`
	Code        string                   `json:"code,omitempty"`
	Message     string                   `json:"message,omitempty"`
}

// CreateCalibrationJob validates the request and stashes it under a fresh
// ID — same "register via POST, run via GET+SSE" split CreateJob uses, and
// for the same reason (a device list can be too large for a GET query
// string). req carries the same Origin/SSH fields as a real scan request:
// calibration now measures international targets over the exact same path
// (local dial vs. the SSH-connected server) the real scan will use for
// them, instead of always measuring from this process regardless of where
// the scan traffic will actually originate.
func (s *BulkPortAuditService) CreateCalibrationJob(ctx context.Context, req BulkPortAuditRequest) (jobID string, targetCount int, err error) {
	targets, err := flattenAuditTargets(req.Devices)
	if err != nil {
		return "", 0, err
	}
	if len(targets) == 0 {
		return "", 0, subnet.CodeError{Code: "INVALID_HOST", Err: errors.New("at least one IP address is required")}
	}
	if len(targets) > maxAuditTargets {
		return "", 0, subnet.CodeError{Code: "TOO_MANY_TARGETS", Err: errors.New("too many target IP addresses")}
	}

	if req.Origin != "local" && req.Origin != "ssh" && req.Origin != "hybrid" && req.Origin != "dual" {
		return "", 0, subnet.CodeError{Code: "INVALID_PORT_MODE", Err: errors.New("origin must be \"local\", \"ssh\", \"hybrid\", or \"dual\"")}
	}
	if req.Origin == "ssh" || req.Origin == "hybrid" || req.Origin == "dual" {
		if err := s.resolveSSHProfile(ctx, &req); err != nil {
			return "", 0, err
		}
		if _, err := validateHost(req.SSHHost); err != nil {
			return "", 0, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: errors.New("a valid SSH host is required")}
		}
	}

	id, err := newAuditJobID()
	if err != nil {
		return "", 0, err
	}

	s.mu.Lock()
	s.calibrationJobs[id] = req
	s.mu.Unlock()

	return id, len(targets), nil
}

// RunCalibration measures every target concurrently (same "one goroutine
// per target, all running at once" shape as runLocalAudit) and streams
// each target's result as it finishes, then a final aggregate summary.
//
// Targets auto-detected as domestic are always measured with a direct
// local dial — that already reflects the real scan (local origin covers
// all domestic traffic, even in hybrid mode). International targets use a
// local dial only under "local" origin; under "ssh"/"hybrid" they're
// measured through the same SSH server the real scan would route them
// through, via one remoteCalibrationProber session per target sharing a
// single SSH connection for the whole job.
func (s *BulkPortAuditService) RunCalibration(ctx context.Context, jobID string, events chan<- CalibrationEvent) error {
	s.mu.Lock()
	req, ok := s.calibrationJobs[jobID]
	if ok {
		delete(s.calibrationJobs, jobID)
	}
	s.mu.Unlock()
	if !ok {
		return subnet.CodeError{Code: "JOB_NOT_FOUND", Err: errors.New("calibration job not found")}
	}

	targets, err := flattenAuditTargets(req.Devices)
	if err != nil {
		return err
	}

	events <- CalibrationEvent{Type: "started", TargetCount: len(targets)}

	// pathsForOrigin mirrors exactly which path(s) the real scan would
	// route this target through for this origin, so calibration measures
	// each target over the same path(s) it will actually be scanned on:
	// "ssh" sends every target over SSH regardless of isDomestic (a
	// target's classification only picks a timeout profile there, it
	// never keeps a target local); "hybrid" sends domestic targets locally
	// and international ones remotely (one path each); "dual" — like the
	// real dual scan — hits every target from BOTH paths at once, so it
	// returns both and calibration measures each one independently
	// (two goroutines, two live ramps, two final rates for the same IP).
	pathsForOrigin := func(t auditTarget) []string {
		switch req.Origin {
		case "ssh":
			return []string{"remote"}
		case "hybrid":
			if t.isDomestic {
				return []string{"local"}
			}
			return []string{"remote"}
		case "dual":
			return []string{"local", "remote"}
		default:
			return []string{"local"}
		}
	}

	type calibrationTask struct {
		targetIndex int
		target      auditTarget
		source      string
	}
	var tasks []calibrationTask
	needsSSH := false
	for i, t := range targets {
		for _, source := range pathsForOrigin(t) {
			tasks = append(tasks, calibrationTask{targetIndex: i, target: t, source: source})
			if source == "remote" {
				needsSSH = true
			}
		}
	}

	var sshClient *ssh.Client
	if needsSSH {
		var owned bool
		sshClient, owned, err = s.acquireSSHClient(req)
		if err != nil {
			return err
		}
		if owned {
			defer sshClient.Close()
		}
	}

	results := make([]CalibrationTargetResult, len(tasks))
	var wg sync.WaitGroup
	for ti, task := range tasks {
		wg.Add(1)
		go func(ti int, task calibrationTask) {
			defer wg.Done()
			// A hard ceiling per target — RTT probing + the coarse ramp +
			// the refinement pass are all bounded individually, but a
			// heavily-firewalled real target (almost every probe hits the
			// full timeout) can still stack those bounds up to a lot more
			// than the "a few tens of seconds" this feature promises.
			// This guarantees calibration always finishes with whatever
			// it has, rather than one slow/unresponsive target holding up
			// (or effectively hanging) the whole run.
			targetCtx, cancel := context.WithTimeout(ctx, calibrationPerTargetDeadline)
			defer cancel()

			target := task.target
			probe := calibrationProbeFunc(localCalibrationProbe)
			if task.source == "remote" {
				prober, err := newRemoteCalibrationProber(sshClient)
				if err != nil {
					// The real scan would also fail to reach this target
					// over SSH — reported as an uncalibrated result rather
					// than aborting every other target's measurement.
					results[ti] = CalibrationTargetResult{IP: target.ip, DeviceName: target.deviceName, IsDomestic: target.isDomestic, RecommendedDialTimeoutMs: defaultDialTimeoutInternationalMs, Source: task.source}
					events <- CalibrationEvent{Type: "target_result", TargetIndex: task.targetIndex, TargetCount: len(targets), IP: target.ip, Source: task.source, Result: &results[ti]}
					return
				}
				defer prober.close()
				probe = prober.probe
			}

			result := calibrateTarget(targetCtx, target, probe, func(phase string, step int, rate float64, degraded bool) {
				events <- CalibrationEvent{Type: "target_progress", TargetIndex: task.targetIndex, TargetCount: len(targets), IP: target.ip, Source: task.source, Phase: phase, Step: step, Rate: rate, Degraded: degraded}
			})
			result.Source = task.source
			results[ti] = result
			events <- CalibrationEvent{Type: "target_result", TargetIndex: task.targetIndex, TargetCount: len(targets), IP: target.ip, Source: task.source, Result: &result}
		}(ti, task)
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
// this file against one target and returns what it learned. probe is the
// actual dial primitive (local or SSH-remote — see calibrationProbeFunc);
// progress is called as each phase/step advances, for the caller to turn
// into SSE events.
func calibrateTarget(ctx context.Context, target auditTarget, probe calibrationProbeFunc, progress func(phase string, step int, rate float64, degraded bool)) CalibrationTargetResult {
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
		progress("rtt", i+1, 0, false)
		port := nextPort()
		status, elapsed := probe(ctx, calibrationRTTProbeTimeout, target.ip, port)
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
	baselineAvgMs := 0.0
	if len(definitiveTimes) > 0 {
		var sum time.Duration
		for _, t := range definitiveTimes {
			sum += t
		}
		baselineAvgMs = float64(sum.Milliseconds()) / float64(len(definitiveTimes))
	}

	// Phase 2: rate ramp. testRampRate holds a fixed rate for a short
	// burst and reports whether it looked degraded — by either of two
	// independent signals: the filtered-result ratio jumping well above
	// the phase-1 baseline, or — usually the first thing to move under
	// real load — the average response time of DEFINITIVE (non-filtered)
	// replies growing well past the phase-1 baseline latency. Both the
	// coarse doubling pass and the finer refinement pass below share this
	// same test.
	dialTimeout := time.Duration(result.RecommendedDialTimeoutMs) * time.Millisecond
	testRampRate := func(rate float64) (degraded bool, attempted int) {
		interval := time.Duration(float64(time.Second) / rate)
		stepStart := time.Now()
		filteredCount := 0
		var stepDefiniteSum time.Duration
		stepDefiniteCount := 0
		for i := 0; i < calibrationStepPortCount; i++ {
			if ctx.Err() != nil || time.Since(stepStart) > calibrationStepBudget {
				break
			}
			port := nextPort()
			// probeStart/callElapsed measure the whole call including any
			// SSH round-trip — that's what has to feed the pacing below, so
			// the target is actually probed at the requested rate. elapsed
			// (from probe itself) is the dial-only duration used for the
			// RTT/degradation math, which must stay free of that same
			// round-trip time or a remote target would always look
			// "slower" than it really is.
			probeStart := time.Now()
			status, elapsed := probe(ctx, dialTimeout, target.ip, port)
			callElapsed := time.Since(probeStart)
			attempted++
			if status == "filtered" {
				filteredCount++
			} else {
				stepDefiniteSum += elapsed
				stepDefiniteCount++
				if status == "open" {
					openPorts = append(openPorts, port)
				}
			}
			if remaining := interval - callElapsed; remaining > 0 {
				select {
				case <-ctx.Done():
				case <-time.After(remaining):
				}
			}
		}
		if attempted == 0 {
			return false, 0
		}

		stepFilteredRatio := float64(filteredCount) / float64(attempted)
		filteredDegraded := stepFilteredRatio-baselineFilteredRatio > calibrationDegradationThreshold

		latencyDegraded := false
		if baselineAvgMs > 0 && stepDefiniteCount > 0 {
			stepAvgMs := float64(stepDefiniteSum.Milliseconds()) / float64(stepDefiniteCount)
			latencyDegraded = stepAvgMs > baselineAvgMs*calibrationLatencyDegradationFactor
		}

		return filteredDegraded || latencyDegraded, attempted
	}

	// Phase 2a: coarse doubling — no fixed rate ceiling to stop at; the
	// loop keeps going until it either hits real degradation (recording
	// badRate) or runs out of steps (calibrationRampMaxSteps, a loop
	// safety valve, not a meaningful limit).
	rate := calibrationRampStartRate
	lastGoodRate := rate
	badRate := 0.0
	for step := 0; step < calibrationRampMaxSteps; step++ {
		if ctx.Err() != nil {
			break
		}
		degraded, attempted := testRampRate(rate)
		if attempted == 0 {
			break
		}
		progress("ramp", step+1, rate, degraded)
		if degraded {
			badRate = rate
			break
		}
		lastGoodRate = rate
		rate *= 2
	}

	// Phase 2b: refine — once a "good" (lastGoodRate) and a "bad"
	// (badRate) point are known, narrow the gap between them with a
	// binary search instead of leaving the coarse ~2x gap the doubling
	// pass found it at. Stops once the gap is small enough that it
	// couldn't meaningfully add even 2 more ports/sec.
	if badRate > 0 {
		low, high := lastGoodRate, badRate
		refineStep := 0
		for high-low > calibrationRefinementMinGap {
			refineStep++
			mid := (low + high) / 2
			degraded, attempted := testRampRate(mid)
			if attempted == 0 {
				break
			}
			progress("refine", refineStep, mid, degraded)
			if degraded {
				high = mid
			} else {
				low = mid
				lastGoodRate = mid
			}
		}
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
	minRate := math.Inf(1) // no fixed rate ceiling to start from anymore — track the true minimum seen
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
	if math.IsInf(minRate, 1) {
		minRate = defaultTargetPortsPerSecond // no results at all — nothing measured, fall back
	}
	summary.RecommendedDialTimeoutDomesticMs = domesticMax
	summary.RecommendedDialTimeoutInternationalMs = intlMax
	summary.RecommendedTargetRateLimit = minRate
	return summary
}
