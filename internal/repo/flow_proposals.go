package repo

// The proposal ledger of the self-optimization loop (A3): the immutable
// records of every suggested template change, the effect path that publishes
// a proposal, and the observation window that rolls it back when the metrics
// degrade. The risk verdict and the offline evaluation are computed by the
// workflow package and the LLM never writes a template version — this file
// only records and enforces.

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"looplite/internal/domain"
	"looplite/internal/workflow"

	"gorm.io/gorm"
)

// ErrProposalConflict means the proposal moved since the caller read it: a
// decision already fell, or the template left the version the proposal
// produced.
var ErrProposalConflict = errors.New("template proposal was changed by someone else")

// ErrProposalNotFound means the id names no proposal on record.
var ErrProposalNotFound = errors.New("template proposal not found")

// ErrFrequencyLimit means the template had an automatic effect inside the
// cooldown, so this proposal may not take effect without a human.
var ErrFrequencyLimit = errors.New("template proposal hits the auto-effect frequency limit")

// The hard constraints of A8, as constants the tests read.
const (
	// ObservationOrders closes the observation window once this many done
	// orders ran the new version.
	ObservationOrders = 10
	// ObservationWindow is the fallback close: fourteen days after the
	// effect, whichever comes first.
	ObservationWindow = 14 * 24 * time.Hour
	// AutoEffectCooldown is the minimum spacing of automatic effects on one
	// template: once every seven days.
	AutoEffectCooldown = 7 * 24 * time.Hour
)

// PutTemplateProposal records a new proposal. The record is immutable from
// here on: decisions and rollbacks go through their own methods.
func (r *FlowTemplatesRepo) PutTemplateProposal(p domain.TemplateProposal) (domain.TemplateProposal, error) {
	p.ID = newCollabID("proposal")
	p.CreatedAt = time.Now().UTC()
	row := proposalRow(p)
	row.Created = timePtr(p.CreatedAt)
	if err := r.DB.Create(&row).Error; err != nil {
		return domain.TemplateProposal{}, err
	}
	return p, nil
}

// TemplateProposal reads one proposal.
func (r *FlowTemplatesRepo) TemplateProposal(id string) (domain.TemplateProposal, bool) {
	var row workflowTemplateProposalRow
	if err := r.DB.Where("id = ?", strings.TrimSpace(id)).Take(&row).Error; err != nil {
		return domain.TemplateProposal{}, false
	}
	return proposalFromRow(row), true
}

// TemplateProposals lists the proposals of one template, newest first. An
// empty template id lists them all.
//
// The order has two keys: MySQL stores a timestamp with a millisecond
// precision, so two proposals written in the same millisecond would come back
// in an order the database alone decides. The id settles it, and it settles
// it the same way on every database.
func (r *FlowTemplatesRepo) TemplateProposals(templateID string) []domain.TemplateProposal {
	query := r.DB.Order("created_at DESC, id DESC")
	if id := strings.TrimSpace(templateID); id != "" {
		query = query.Where("template_id = ?", id)
	}
	var rows []workflowTemplateProposalRow
	if err := query.Find(&rows).Error; err != nil {
		return []domain.TemplateProposal{}
	}
	out := make([]domain.TemplateProposal, 0, len(rows))
	for _, row := range rows {
		out = append(out, proposalFromRow(row))
	}
	return out
}

// TemplateBaseline aggregates the last twenty done orders of a template —
// the snapshot a proposal records as its yardstick.
func (r *FlowTemplatesRepo) TemplateBaseline(templateID string) domain.WindowMetrics {
	return workflow.WindowMetricsOf(r.orderObservations(r.orders.DoneWorkOrdersForTemplate(templateID, 20)))
}

// AutoEffectCooldownActive reports whether the template took an automatic
// effect within the cooldown. A hit forces the next proposal to a human.
// The window counts from the effect time (decided_at), not the proposal
// time: a proposal parked long before it took effect must not shorten the
// cooldown of the change that actually shipped.
func (r *FlowTemplatesRepo) AutoEffectCooldownActive(templateID string, now time.Time) bool {
	var count int64
	r.DB.Model(&workflowTemplateProposalRow{}).
		Where("template_id = ? AND status = ? AND decided_at >= ?",
			strings.TrimSpace(templateID), domain.ProposalAutoEffective, now.Add(-AutoEffectCooldown)).
		Count(&count)
	return count > 0
}

// DecideTemplateProposal files the human verdict. Reject parks the proposal
// for good; adopt publishes the proposed definition as the next version and
// records it in the same transaction.
func (r *FlowTemplatesRepo) DecideTemplateProposal(id, decision, decider, note string, now time.Time) (domain.TemplateProposal, error) {
	proposal, found := r.TemplateProposal(id)
	if !found {
		return domain.TemplateProposal{}, ErrProposalNotFound
	}
	if proposal.Status != domain.ProposalPending {
		return domain.TemplateProposal{}, ErrProposalConflict
	}
	switch decision {
	case "adopt":
		if err := workflow.ValidateTemplate(proposal.NewDefinition); err != nil {
			return domain.TemplateProposal{}, err
		}
		err := r.DB.Transaction(func(tx *gorm.DB) error {
			current := proposalRowCurrent(tx, id)
			if current != domain.ProposalPending {
				return ErrProposalConflict
			}
			published, err := publishTemplateTx(tx, proposal.NewDefinition, decider, now)
			if err != nil {
				return err
			}
			return tx.Model(&workflowTemplateProposalRow{}).Where("id = ?", id).Updates(map[string]any{
				"proposed_version": published.Version,
				"status":           domain.ProposalAdopted,
				"decided_by":       strings.TrimSpace(decider),
				"decision_note":    note,
				"decided_at":       timePtr(now),
			}).Error
		})
		if err != nil {
			return domain.TemplateProposal{}, err
		}
	case "reject":
		if err := r.DB.Model(&workflowTemplateProposalRow{}).Where("id = ?", id).Updates(map[string]any{
			"status":        domain.ProposalRejected,
			"decided_by":    strings.TrimSpace(decider),
			"decision_note": note,
			"decided_at":    timePtr(now),
		}).Error; err != nil {
			return domain.TemplateProposal{}, err
		}
	default:
		return domain.TemplateProposal{}, errors.New("decision must be adopt or reject")
	}
	fresh, _ := r.TemplateProposal(id)
	return fresh, nil
}

// AutoEffectTemplateProposal publishes the proposed definition without a
// human and opens the observation window. The cooldown is enforced again
// inside the transaction, so two racing proposals cannot both slip through.
func (r *FlowTemplatesRepo) AutoEffectTemplateProposal(id string, now time.Time) (domain.TemplateProposal, error) {
	proposal, found := r.TemplateProposal(id)
	if !found {
		return domain.TemplateProposal{}, ErrProposalNotFound
	}
	if err := workflow.ValidateTemplate(proposal.NewDefinition); err != nil {
		return domain.TemplateProposal{}, err
	}
	if err := r.DB.Transaction(func(tx *gorm.DB) error {
		var recent int64
		if err := tx.Model(&workflowTemplateProposalRow{}).
			Where("template_id = ? AND status = ? AND decided_at >= ?",
				proposal.TemplateID, domain.ProposalAutoEffective, now.Add(-AutoEffectCooldown)).
			Count(&recent).Error; err != nil {
			return err
		}
		if recent > 0 {
			return ErrFrequencyLimit
		}
		current := proposalRowCurrent(tx, id)
		if current != domain.ProposalPending {
			return ErrProposalConflict
		}
		published, err := publishTemplateTx(tx, proposal.NewDefinition, proposal.ProposedBy, now)
		if err != nil {
			return err
		}
		proposal.ProposedVersion = published.Version
		proposal.Status = domain.ProposalAutoEffective
		return tx.Model(&workflowTemplateProposalRow{}).Where("id = ?", id).Updates(map[string]any{
			"proposed_version": published.Version,
			"status":           domain.ProposalAutoEffective,
			"decided_at":       timePtr(now),
		}).Error
	}); err != nil {
		return domain.TemplateProposal{}, err
	}
	fresh, _ := r.TemplateProposal(id)
	return fresh, nil
}

// RollbackTemplateProposal moves the template back to the version the
// proposal started from and records the rollback on the proposal. It works
// while the proposal's version is still the current one.
func (r *FlowTemplatesRepo) RollbackTemplateProposal(id, reason string, now time.Time) (domain.TemplateProposal, error) {
	proposal, found := r.TemplateProposal(id)
	if !found {
		return domain.TemplateProposal{}, ErrProposalNotFound
	}
	if proposal.ProposedVersion == 0 || proposal.Rollback != nil {
		return domain.TemplateProposal{}, ErrProposalConflict
	}
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		current := templateCurrentVersion(tx, proposal.TemplateID)
		if current != proposal.ProposedVersion {
			return ErrProposalConflict
		}
		if err := rollbackTemplateTx(tx, proposal.TemplateID, proposal.BaseVersion); err != nil {
			return err
		}
		rollback, _ := json.Marshal(domain.ProposalRollback{
			ToVersion: proposal.BaseVersion, Reason: reason, At: now,
		})
		return tx.Model(&workflowTemplateProposalRow{}).Where("id = ?", id).Update("rollback", rollback).Error
	})
	if err != nil {
		return domain.TemplateProposal{}, err
	}
	fresh, _ := r.TemplateProposal(id)
	return fresh, nil
}

// CloseTemplateProposalObservations closes every observation window that ran
// its course — ten done orders on the new version or fourteen days, whichever
// first — and rolls the template back when the window degraded against the
// baseline the proposal recorded. The scheduler calls it on its tick; the
// rolled-back proposals come back for the log.
func (r *FlowTemplatesRepo) CloseTemplateProposalObservations(now time.Time) []domain.TemplateProposal {
	var rows []workflowTemplateProposalRow
	if err := r.DB.Where("status = ? AND proposed_version > 0 AND rollback IS NULL AND observed_until IS NULL",
		domain.ProposalAutoEffective).Find(&rows).Error; err != nil {
		return nil
	}
	var closed []domain.TemplateProposal
	for _, row := range rows {
		proposal := proposalFromRow(row)
		orders := r.orders.DoneWorkOrdersForTemplateVersion(
			proposal.TemplateID, proposal.ProposedVersion, proposal.CreatedAt, ObservationOrders)
		dueByOrders := len(orders) >= ObservationOrders
		dueByTime := !now.Before(proposal.CreatedAt.Add(ObservationWindow))
		if !dueByOrders && !dueByTime {
			continue
		}
		observed := workflow.WindowMetricsOf(r.orderObservations(orders))
		degraded, reasons := workflow.Degraded(proposal.Baseline, observed)
		err := r.DB.Transaction(func(tx *gorm.DB) error {
			if degraded {
				rollback, _ := json.Marshal(domain.ProposalRollback{
					ToVersion: proposal.BaseVersion,
					Reason:    "auto:degradation:" + strings.Join(reasons, ";"),
					At:        now,
					Metrics:   observed,
				})
				if err := rollbackTemplateTx(tx, proposal.TemplateID, proposal.BaseVersion); err != nil {
					return err
				}
				return tx.Model(&workflowTemplateProposalRow{}).Where("id = ?", proposal.ID).
					Update("rollback", rollback).Error
			}
			return tx.Model(&workflowTemplateProposalRow{}).Where("id = ?", proposal.ID).
				Update("observed_until", timePtr(now)).Error
		})
		if err != nil {
			continue
		}
		if fresh, found := r.TemplateProposal(proposal.ID); found {
			closed = append(closed, fresh)
		}
	}
	return closed
}

// orderObservations assembles completed orders into what the metrics read.
func (r *FlowTemplatesRepo) orderObservations(orders []domain.WorkOrder) []workflow.OrderObservation {
	out := make([]workflow.OrderObservation, 0, len(orders))
	for _, order := range orders {
		out = append(out, workflow.OrderObservation{
			Events:     r.orders.WorkOrderEvents(order.ID),
			Acceptance: r.orders.AcceptanceResults(order.ID),
		})
	}
	return out
}

// proposalRow flattens a proposal for storage.
func proposalRow(p domain.TemplateProposal) workflowTemplateProposalRow {
	row := workflowTemplateProposalRow{
		ID: p.ID, TemplateID: p.TemplateID,
		BaseVersion: p.BaseVersion, ProposedVersion: p.ProposedVersion,
		Instruction:   p.Instruction,
		NewDefinition: jsonBytes(p.NewDefinition),
		Baseline:      jsonBytes(p.Baseline),
		Risk:          jsonBytes(p.Risk),
		Evaluation:    jsonBytes(p.Evaluation),
		Status:        p.Status, StatusReason: p.StatusReason,
		ProposedBy: p.ProposedBy,
		DecidedBy:  p.DecidedBy, DecisionNote: p.DecisionNote,
	}
	if p.Rollback != nil {
		row.Rollback = jsonBytes(p.Rollback)
	}
	return row
}

func proposalFromRow(row workflowTemplateProposalRow) domain.TemplateProposal {
	var p domain.TemplateProposal
	p.ID = row.ID
	p.TemplateID = row.TemplateID
	p.BaseVersion = row.BaseVersion
	p.ProposedVersion = row.ProposedVersion
	p.Instruction = row.Instruction
	_ = jsonUnmarshal(row.NewDefinition, &p.NewDefinition)
	_ = jsonUnmarshal(row.Baseline, &p.Baseline)
	_ = jsonUnmarshal(row.Risk, &p.Risk)
	_ = jsonUnmarshal(row.Evaluation, &p.Evaluation)
	p.Status = row.Status
	p.StatusReason = row.StatusReason
	p.ProposedBy = row.ProposedBy
	p.DecidedBy = row.DecidedBy
	p.DecisionNote = row.DecisionNote
	if len(row.Rollback) > 0 {
		rollback := &domain.ProposalRollback{}
		if jsonUnmarshal(row.Rollback, rollback) == nil {
			p.Rollback = rollback
		}
	}
	if row.DecidedAt != nil {
		p.DecidedAt = *row.DecidedAt
	}
	if row.ObservedUntil != nil {
		p.ObservedUntil = row.ObservedUntil
	}
	if row.Created != nil {
		p.CreatedAt = *row.Created
	}
	return p
}

// proposalRowCurrent reads the status straight from the table inside a
// transaction, so a decision cannot race itself.
func proposalRowCurrent(tx *gorm.DB, id string) string {
	var status string
	tx.Model(&workflowTemplateProposalRow{}).Where("id = ?", id).
		Select("status").Scan(&status)
	return status
}

// templateCurrentVersion reads the current version of a template inside a
// transaction.
func templateCurrentVersion(tx *gorm.DB, templateID string) int {
	var version int
	tx.Model(&flowTemplateVersionRow{}).
		Where("template_id = ? AND current = ?", templateID, true).
		Select("COALESCE(version, 0)").Scan(&version)
	return version
}

// TemplateSampleSufficient reports whether the template's last twenty done
// orders clear the sample threshold (fifteen complete loops). Below it,
// every proposal waits for a human whatever the risk verdict said.
func (r *FlowTemplatesRepo) TemplateSampleSufficient(templateID string) bool {
	return workflow.SampleSufficient(r.orderObservations(r.orders.DoneWorkOrdersForTemplate(templateID, 20)))
}
