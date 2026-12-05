package workflow

// The metric floor of the self-optimization loop (A3/D25): every number the
// loop judges on derives from the work order timeline and the acceptance
// results the platform already writes — no side table, no instrumentation.
// The functions here are pure: they read slices, they count.

import (
	"fmt"
	"sort"
	"time"

	"looplite/internal/domain"
)

// OrderObservation is one completed work order as the metrics see it: its
// timeline and its filed acceptance verdicts.
type OrderObservation struct {
	Events     []domain.WorkOrderEvent
	Acceptance []domain.AcceptanceResult
}

// WindowMetrics is the metric snapshot of one window of completed orders:
// the baseline taken before a proposal, or the observation window taken
// after it took effect. The type lives in domain, so a proposal record can
// carry its baseline snapshot; see there.

// GateReturnRate is the share of reviewed orders the gate sent back.
func GateReturnRate(m domain.WindowMetrics) float64 {
	if m.OrdersInReview == 0 {
		return 0
	}
	return float64(m.OrdersRejected) / float64(m.OrdersInReview)
}

// AcceptanceFailRate is the share of filed verdicts that judged fail.
func AcceptanceFailRate(m domain.WindowMetrics) float64 {
	if m.AcceptanceResults == 0 {
		return 0
	}
	return float64(m.AcceptanceFailed) / float64(m.AcceptanceResults)
}

// WindowMetricsOf aggregates a window of completed orders.
func WindowMetricsOf(orders []OrderObservation) domain.WindowMetrics {
	out := domain.WindowMetrics{}
	durations := map[string][]int64{}
	for _, order := range orders {
		spans := nodeSpans(order.Events)
		for nodeID, span := range spans {
			durations[nodeID] = append(durations[nodeID], span.Milliseconds())
		}
		has := func(eventType string) bool {
			for _, event := range order.Events {
				if event.Type == eventType {
					return true
				}
			}
			return false
		}
		if has(ActionSubmit) {
			out.OrdersInReview++
		}
		if has(ActionReject) {
			out.OrdersRejected++
		}
		for _, result := range order.Acceptance {
			out.AcceptanceResults++
			if result.Verdict == "fail" {
				out.AcceptanceFailed++
			}
		}
	}
	for nodeID, samples := range durations {
		sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
		out.NodeDurations = append(out.NodeDurations, domain.NodeDurationMetric{
			NodeID: nodeID, MedianMS: samples[len(samples)/2], Samples: len(samples),
		})
	}
	sort.Slice(out.NodeDurations, func(i, j int) bool {
		return out.NodeDurations[i].NodeID < out.NodeDurations[j].NodeID
	})
	return out
}

// nodeSpans measures per node how long the order sat on it: the span from
// the first to the last timeline event carrying the node id. A node with a
// single event has no measurable span and counts no sample.
func nodeSpans(events []domain.WorkOrderEvent) map[string]time.Duration {
	first, last := map[string]time.Time{}, map[string]time.Time{}
	for _, event := range events {
		if event.NodeID == "" {
			continue
		}
		at := event.CreatedAt
		if before, seen := first[event.NodeID]; !seen || at.Before(before) {
			first[event.NodeID] = at
		}
		if after, seen := last[event.NodeID]; !seen || at.After(after) {
			last[event.NodeID] = at
		}
	}
	out := map[string]time.Duration{}
	for nodeID, begin := range first {
		if span := last[nodeID].Sub(begin); span > 0 {
			out[nodeID] = span
		}
	}
	return out
}

// CompleteSampleCount counts the orders of the window that walked the whole
// loop: claimed, submitted and approved. The sample threshold of A8 needs
// fifteen of the last twenty.
func CompleteSampleCount(orders []OrderObservation) int {
	complete := 0
	for _, order := range orders {
		has := func(eventType string) bool {
			for _, event := range order.Events {
				if event.Type == eventType {
					return true
				}
			}
			return false
		}
		if has(ActionClaim) && has(ActionSubmit) && has(ActionApprove) {
			complete++
		}
	}
	return complete
}

// SampleThreshold is the sample gate of A8: of the last twenty completed
// orders at least fifteen must have walked the whole loop, or every
// proposal this template produces waits for a human.
const (
	SampleWindow   = 20
	SampleRequired = 15
)

// SampleSufficient reports whether the window clears the threshold.
func SampleSufficient(orders []OrderObservation) bool {
	return CompleteSampleCount(orders) >= SampleRequired
}

// Degradation thresholds of A8: node duration median up a third, gate
// returns or acceptance fails up ten points.
const (
	NodeDurationRise  = 1.3
	RateRisePoints    = 0.10
	NodeSampleMinimum = 8
)

// Degraded compares the observation window against the baseline. Every rule
// that fires comes back with a reason, so the rollback record says exactly
// why the template went back.
func Degraded(base, observed domain.WindowMetrics) (bool, []string) {
	var reasons []string
	baseNodes := map[string]domain.NodeDurationMetric{}
	for _, node := range base.NodeDurations {
		baseNodes[node.NodeID] = node
	}
	for _, node := range observed.NodeDurations {
		before, shared := baseNodes[node.NodeID]
		if !shared || before.MedianMS <= 0 {
			continue
		}
		if node.Samples >= NodeSampleMinimum && float64(node.MedianMS) > float64(before.MedianMS)*NodeDurationRise {
			reasons = append(reasons, fmt.Sprintf("node_duration:%s:%dms->%dms",
				node.NodeID, before.MedianMS, node.MedianMS))
		}
	}
	// The rate rules read as whole percentage points; the epsilon keeps
	// "exactly ten points" from falling to float dust.
	const points = 100.0
	if (GateReturnRate(observed)-GateReturnRate(base))*points >= RateRisePoints*points-1e-6 {
		reasons = append(reasons, fmt.Sprintf("gate_return_rate:%.2f->%.2f",
			GateReturnRate(base), GateReturnRate(observed)))
	}
	if (AcceptanceFailRate(observed)-AcceptanceFailRate(base))*points >= RateRisePoints*points-1e-6 {
		reasons = append(reasons, fmt.Sprintf("acceptance_fail_rate:%.2f->%.2f",
			AcceptanceFailRate(base), AcceptanceFailRate(observed)))
	}
	return len(reasons) > 0, reasons
}
