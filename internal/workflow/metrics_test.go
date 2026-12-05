package workflow

// The metric floor: window aggregation, the sample threshold and the three
// degradation thresholds of A8, as pure tests over hand-built windows.

import (
	"testing"
	"time"

	"looplite/internal/domain"
)

func event(orderID, eventType, nodeID string, at time.Time) domain.WorkOrderEvent {
	return domain.WorkOrderEvent{WorkOrderID: orderID, Type: eventType, NodeID: nodeID, CreatedAt: at}
}

func result(orderID, verdict string) domain.AcceptanceResult {
	return domain.AcceptanceResult{WorkOrderID: orderID, Judge: "agent", Verdict: verdict, JudgedAt: time.Now().UTC()}
}

// walkedOrder builds the event chain of one order that ran the whole loop on
// one node, taking the given time on the node.
func walkedOrder(orderID, nodeID string, span time.Duration, start time.Time, rejected bool) OrderObservation {
	events := []domain.WorkOrderEvent{
		event(orderID, ActionClaim, nodeID, start),
		event(orderID, ActionStart, nodeID, start),
		event(orderID, ActionSubmit, nodeID, start.Add(span)),
	}
	outcome := ActionApprove
	if rejected {
		outcome = ActionReject
	}
	events = append(events, event(orderID, outcome, nodeID, start.Add(span)))
	return OrderObservation{
		Events:     events,
		Acceptance: []domain.AcceptanceResult{result(orderID, "pass")},
	}
}

func TestWindowMetricsCountTheTimeline(t *testing.T) {
	start := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	window := []OrderObservation{
		walkedOrder("o1", "work", 10*time.Minute, start, false),
		walkedOrder("o2", "work", 30*time.Minute, start, true),
		{
			Events:     []domain.WorkOrderEvent{event("o3", ActionClaim, "work", start), event("o3", ActionApprove, "work", start.Add(time.Hour))},
			Acceptance: []domain.AcceptanceResult{result("o3", "fail"), result("o3", "pass")},
		},
	}
	metrics := WindowMetricsOf(window)
	if metrics.OrdersInReview != 2 {
		t.Fatalf("orders in review = %d, want 2", metrics.OrdersInReview)
	}
	if metrics.OrdersRejected != 1 {
		t.Fatalf("rejected = %d, want 1", metrics.OrdersRejected)
	}
	if metrics.AcceptanceResults != 4 || metrics.AcceptanceFailed != 1 {
		t.Fatalf("acceptance = %d/%d failed, want 1/4", metrics.AcceptanceFailed, metrics.AcceptanceResults)
	}
	if rate := GateReturnRate(metrics); rate != 0.5 {
		t.Fatalf("gate return rate = %.2f, want 0.50", rate)
	}
	if rate := AcceptanceFailRate(metrics); rate != 0.25 {
		t.Fatalf("acceptance fail rate = %.2f, want 0.25", rate)
	}
	var work domain.NodeDurationMetric
	for _, node := range metrics.NodeDurations {
		if node.NodeID == "work" {
			work = node
		}
	}
	if work.Samples != 3 {
		t.Fatalf("work node samples = %d, want 3 (every multi-event node counts)", work.Samples)
	}
	if work.MedianMS != 30*60*1000 {
		t.Fatalf("work node median = %dms, want 30min (the median of 10m/30m/60m)", work.MedianMS)
	}
}

func TestSampleThresholdNeedsFifteenOfTwenty(t *testing.T) {
	build := func(complete int) []OrderObservation {
		start := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
		var orders []OrderObservation
		for i := 0; i < 20; i++ {
			if i < complete {
				orders = append(orders, walkedOrder(fmtOrder(i), "work", time.Minute, start, false))
				continue
			}
			// Incomplete: claimed and approved without a submit — an order
			// that never really walked the loop.
			orders = append(orders, OrderObservation{
				Events: []domain.WorkOrderEvent{
					event(fmtOrder(i), ActionClaim, "work", start),
					event(fmtOrder(i), ActionApprove, "work", start.Add(time.Minute)),
				},
			})
		}
		return orders
	}
	if !SampleSufficient(build(15)) {
		t.Fatal("15 of 20 complete, want sufficient")
	}
	if SampleSufficient(build(14)) {
		t.Fatal("14 of 20 complete, want insufficient")
	}
}

func fmtOrder(i int) string { return "o" + string(rune('a'+i%26)) + string(rune('0'+i/26)) }

func TestDegradationThresholds(t *testing.T) {
	base := domain.WindowMetrics{
		NodeDurations:     []domain.NodeDurationMetric{{NodeID: "work", MedianMS: 1000, Samples: 20}},
		OrdersInReview:    10,
		OrdersRejected:    2,
		AcceptanceResults: 20,
		AcceptanceFailed:  4,
	}

	// A third slower with enough samples: degrade.
	slow := base
	slow.NodeDurations = []domain.NodeDurationMetric{{NodeID: "work", MedianMS: 1301, Samples: 8}}
	degraded, reasons := Degraded(base, slow)
	if !degraded || len(reasons) != 1 {
		t.Fatalf("1301ms over 1000ms: degraded=%v reasons=%v", degraded, reasons)
	}

	// A third slower but only seven samples: below the sample floor, no.
	few := slow
	few.NodeDurations = []domain.NodeDurationMetric{{NodeID: "work", MedianMS: 2000, Samples: 7}}
	if degraded, _ := Degraded(base, few); degraded {
		t.Fatal("few samples must not judge node duration")
	}

	// 29% slower: under the line.
	better := base
	better.NodeDurations = []domain.NodeDurationMetric{{NodeID: "work", MedianMS: 1299, Samples: 9}}
	if degraded, _ := Degraded(base, better); degraded {
		t.Fatal("1299ms over 1000ms is 29.9%, under the line")
	}

	// Gate returns up from 20% to 30%: exactly ten points, degrade.
	returns := domain.WindowMetrics{OrdersInReview: 10, OrdersRejected: 3}
	degraded, reasons = Degraded(base, returns)
	if !degraded || !containsReason(reasons, "gate_return_rate") {
		t.Fatalf("gate returns 0.20->0.30: degraded=%v reasons=%v", degraded, reasons)
	}

	// Acceptance fails up from 20% to 29%: under the line.
	fails := domain.WindowMetrics{OrdersInReview: 10, OrdersRejected: 2, AcceptanceResults: 20, AcceptanceFailed: 5}
	if degraded, reasons := Degraded(base, fails); degraded {
		t.Fatalf("acceptance fails 0.20->0.25 is under the line: %v", reasons)
	}

	// Nothing moved: healthy.
	if degraded, _ := Degraded(base, base); degraded {
		t.Fatal("the same window must not degrade")
	}
}

func containsReason(reasons []string, prefix string) bool {
	for _, reason := range reasons {
		if len(reason) >= len(prefix) && reason[:len(prefix)] == prefix {
			return true
		}
	}
	return false
}
