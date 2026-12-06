package main

// The schedule trigger of D19: a ticker fires the rules whose stored next run
// has passed. Firing generates one open, claimable work order per occurrence
// — the platform dispatches work, it never runs it.

import (
	"context"
	"log"
	"time"

	"looplite/internal/repo"
)

// scheduleTickInterval is how often the trigger looks for due rules. Cron
// expressions have minute granularity, so half a minute loses nothing.
const scheduleTickInterval = 30 * time.Second

// startScheduler runs the trigger until the returned stop is called.
func startScheduler(store *repo.Store) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		ticker := time.NewTicker(scheduleTickInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				now = now.UTC()
				fireDueRules(store, now)
				closeProposalObservations(store, now)
			}
		}
	}()
	return cancel
}

// fireDueRules fires every rule due at the given moment and logs what
// happened: each generated order, and each rule that could not build one.
func fireDueRules(store *repo.Store, now time.Time) {
	fired, skipped, problems := store.FireDueScheduleRules(now)
	for _, order := range fired {
		log.Printf("schedule: generated work order %s (%s)", order.ID, order.Title)
	}
	// A rule inside its cooldown still advances — it only reports why it
	// kept quiet (A5 ruling).
	for _, skip := range skipped {
		log.Printf("schedule: rule %s (%s) skipped, cooldown until %s",
			skip.RuleID, skip.Name, skip.Until.Format("2006-01-02 15:04"))
	}
	for _, err := range problems {
		log.Printf("schedule: %v", err)
	}
}

// closeProposalObservations closes the observation windows of the
// self-optimization loop that ran their course (A3): a healthy window just
// closes, a degraded one rolls the template back and the rollback lands in
// the proposal record.
func closeProposalObservations(store *repo.Store, now time.Time) {
	for _, proposal := range store.CloseTemplateProposalObservations(now) {
		if proposal.Rollback != nil {
			log.Printf("self-opt: template %s rolled back to v%d (%s) — proposal %s",
				proposal.TemplateID, proposal.Rollback.ToVersion, proposal.Rollback.Reason, proposal.ID)
			continue
		}
		log.Printf("self-opt: observation window of template %s closed healthy — proposal %s",
			proposal.TemplateID, proposal.ID)
	}
}
