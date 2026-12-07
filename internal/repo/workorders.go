package repo

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"looplite/internal/domain"
	"looplite/internal/workflow"

	"gorm.io/gorm"
)

// ErrWorkOrderConflict reports that the work order changed under the caller's
// feet: another agent claimed it first, or a write-back ran with a version
// that is no longer current.
var ErrWorkOrderConflict = errors.New("work order was changed by someone else")

// workOrderSeq disambiguates work order ids minted inside the same clock tick.
var workOrderSeq atomic.Int64

// NewWorkOrderID mints a work order id. Every exit that opens an order — the
// HTTP route, the schedule trigger — mints it here.
func NewWorkOrderID() string {
	return fmt.Sprintf("wo-%013d-%04d", time.Now().UTC().UnixNano(), workOrderSeq.Add(1)%10000)
}

// WorkOrdersRepo owns the work orders: the unit the platform hands out.
type WorkOrdersRepo struct {
	*deps
	// users and notifications back the @mention inbox: the comment write
	// path resolves logins and mints one notification per (comment,
	// recipient). Both are injected in newStore (A-MENTIONS).
	users         *UsersRepo
	notifications *NotificationsRepo
}

// PutWorkOrder writes a work order together with the collections that belong
// to it. The collections are replaced, so the row is the whole truth about
// the order.
func (r *WorkOrdersRepo) PutWorkOrder(v domain.WorkOrder) error {
	id := strings.TrimSpace(v.ID)
	if id == "" {
		return errors.New("work order id is required")
	}
	now := time.Now().UTC()
	if v.CreatedAt.IsZero() {
		v.CreatedAt = now
	}
	v.UpdatedAt = now

	return r.DB.Transaction(func(tx *gorm.DB) error {
		created := r.preserveCreatedAt(tx, id, v.CreatedAt)
		if err := upsert(tx, "work_orders", map[string]any{
			"id": id, "project_id": v.ProjectID, "number": v.Number, "title": v.Title,
			"requirement": v.Requirement, "issue_id": v.IssueID,
			"parent_issue_id": v.ParentIssueID, "source_work_order_id": v.SourceWorkOrderID,
			"related_work_order_ids": jsonBytes(v.RelatedWorkOrderIDs),
			"flow_template_id":       v.FlowTemplateID, "flow_template_version": v.FlowTemplateVersion,
			"flow_node_id": v.FlowNodeID, "status": v.Status, "version": v.Version,
			"claimed_by": v.ClaimedBy, "claimed_at": timePtr(v.ClaimedAt),
			"created_at": created, "updated_at": timePtr(v.UpdatedAt),
		}); err != nil {
			return err
		}
		if err := r.writeCollections(tx, v); err != nil {
			return err
		}
		return nil
	})
}

// writeCollections replaces the acceptance conditions, the resource bindings,
// the outputs, the review and the node snapshot of a work order.
func (r *WorkOrdersRepo) writeCollections(tx *gorm.DB, v domain.WorkOrder) error {
	for _, table := range []any{
		&workOrderAcceptanceRow{}, &workOrderResourceRow{},
		&workOrderOutputRow{}, &workOrderReviewRow{}, &workOrderNodeSnapshotRow{},
	} {
		if err := tx.Where("work_order_id = ?", v.ID).Delete(table).Error; err != nil {
			return err
		}
	}
	for position, item := range v.Acceptance {
		row := workOrderAcceptanceRow{
			WorkOrderID: v.ID, ID: item.ID, Title: item.Title,
			Detail: item.Detail, Required: item.Required, Position: position,
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
	}
	for _, item := range v.Resources {
		row := workOrderResourceRow{
			WorkOrderID: v.ID, Type: item.Type, ResourceID: item.ID, Version: item.Version,
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
	}
	for position, item := range v.Outputs {
		row := workOrderOutputRow{
			WorkOrderID: v.ID, Position: position, Kind: item.Kind, Title: item.Title, URL: item.URL,
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
	}
	if v.Review != nil {
		row := workOrderReviewRow{
			WorkOrderID: v.ID, Decision: v.Review.Decision, Reviewer: v.Review.Reviewer,
			Note: v.Review.Note, ReviewedAt: timePtr(v.Review.ReviewedAt),
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
	}
	if v.NodeSnapshot != nil {
		row := workOrderNodeSnapshotRow{
			WorkOrderID: v.ID, NodeID: v.NodeSnapshot.NodeID, Name: v.NodeSnapshot.Name,
			Type: v.NodeSnapshot.Type, RolePrompt: v.NodeSnapshot.RolePrompt,
			NodePrompt: v.NodeSnapshot.NodePrompt, TaskPrompt: v.NodeSnapshot.TaskPrompt,
			Acceptance:        string(jsonBytes(v.NodeSnapshot.Acceptance)),
			Gates:             string(jsonBytes(v.NodeSnapshot.Gates)),
			RequiredResources: string(jsonBytes(v.NodeSnapshot.RequiredResources)),
			RemainingGates:    string(jsonBytes(v.NodeSnapshot.RemainingGates)),
			Created:           timePtr(time.Now().UTC()),
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

// PutWorkOrderGuarded rewrites a work order only when the stored row still
// carries expectedVersion; the version it writes is expectedVersion+1. It is
// the compare-and-swap for the writes that are not state moves: edits of the
// requirement side, appended outputs.
func (r *WorkOrdersRepo) PutWorkOrderGuarded(v domain.WorkOrder, expectedVersion int64) (domain.WorkOrder, error) {
	id := strings.TrimSpace(v.ID)
	if id == "" {
		return domain.WorkOrder{}, errors.New("work order id is required")
	}
	now := time.Now().UTC()
	v.UpdatedAt = now
	v.Version = expectedVersion + 1
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&workOrderRow{}).
			Where("id = ? AND version = ?", id, expectedVersion).
			Updates(map[string]any{
				"project_id": v.ProjectID, "number": v.Number, "title": v.Title,
				"requirement": v.Requirement, "issue_id": v.IssueID,
				"parent_issue_id": v.ParentIssueID, "source_work_order_id": v.SourceWorkOrderID,
				"related_work_order_ids": jsonBytes(v.RelatedWorkOrderIDs),
				"flow_template_id":       v.FlowTemplateID, "flow_template_version": v.FlowTemplateVersion,
				"flow_node_id": v.FlowNodeID, "status": v.Status,
				"claimed_by": v.ClaimedBy, "claimed_at": timePtr(v.ClaimedAt),
				"version": v.Version, "updated_at": timePtr(now),
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrWorkOrderConflict
		}
		return r.writeCollections(tx, v)
	})
	if err != nil {
		return domain.WorkOrder{}, err
	}
	order, found := r.WorkOrder(id)
	if !found {
		return domain.WorkOrder{}, ErrWorkOrderConflict
	}
	return order, nil
}

// preserveCreatedAt keeps the moment a work order was created, even when the
// writer does not know it.
func (r *WorkOrdersRepo) preserveCreatedAt(tx *gorm.DB, id string, fallback time.Time) *time.Time {
	var row workOrderRow
	if err := tx.Select("created_at").Where("id = ?", id).Take(&row).Error; err == nil && row.Created != nil {
		return row.Created
	}
	return timePtr(fallback)
}

// WorkOrder returns the work order with the given id.
func (r *WorkOrdersRepo) WorkOrder(id string) (domain.WorkOrder, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return domain.WorkOrder{}, false
	}
	var row workOrderRow
	if err := r.DB.Where("id = ?", id).Take(&row).Error; err != nil {
		return domain.WorkOrder{}, false
	}
	order := workOrderFromRow(row)
	r.readCollections(&order)
	return order, true
}

// WorkOrders returns the work orders of a project, ordered by their number.
// An empty project id returns the work orders of every project.
func (r *WorkOrdersRepo) WorkOrders(projectID string) []domain.WorkOrder {
	return r.WorkOrdersFiltered(WorkOrderFilter{ProjectID: projectID})
}

// WorkOrderFilter narrows a work order listing. The empty value lists
// everything.
type WorkOrderFilter struct {
	ProjectID      string
	Status         string
	FlowTemplateID string
	ClaimedBy      string
	// IssueID restricts the listing to the work orders that carry out one
	// issue (plan D20): the traceability panel of the issue page.
	IssueID string
	// IDs restricts the listing to the given work orders, e.g. the ones that
	// mention a caller.
	IDs []string
	// Limit and Offset page the listing (A-PAGE). Limit 0 means "no cap",
	// which is how the board reads its counts; the HTTP layer enforces the
	// 200 ceiling on explicit limits.
	Limit  int
	Offset int
}

// workOrdersMatching applies the filter's WHERE conditions. The listing and
// the count share this builder so a page and its total can never disagree.
func (r *WorkOrdersRepo) workOrdersMatching(filter WorkOrderFilter) *gorm.DB {
	query := r.DB.Model(&workOrderRow{})
	if projectID := strings.TrimSpace(filter.ProjectID); projectID != "" {
		query = query.Where("project_id = ?", projectID)
	}
	if status := strings.TrimSpace(filter.Status); status != "" {
		query = query.Where("status = ?", status)
	}
	if templateID := strings.TrimSpace(filter.FlowTemplateID); templateID != "" {
		query = query.Where("flow_template_id = ?", templateID)
	}
	if claimedBy := strings.TrimSpace(filter.ClaimedBy); claimedBy != "" {
		query = query.Where("claimed_by = ?", claimedBy)
	}
	if issueID := strings.TrimSpace(filter.IssueID); issueID != "" {
		query = query.Where("issue_id = ?", issueID)
	}
	if filter.IDs != nil {
		if len(filter.IDs) == 0 {
			return query.Where("1 = 0")
		}
		query = query.Where("id IN ?", filter.IDs)
	}
	return query.Order("number ASC")
}

// WorkOrdersFiltered returns the work orders matching the filter, ordered by
// their number.
func (r *WorkOrdersRepo) WorkOrdersFiltered(filter WorkOrderFilter) []domain.WorkOrder {
	query := r.workOrdersMatching(filter)
	if filter.Limit > 0 {
		query = query.Limit(filter.Limit)
	}
	if filter.Offset > 0 {
		query = query.Offset(filter.Offset)
	}
	var rows []workOrderRow
	if err := query.Find(&rows).Error; err != nil {
		return []domain.WorkOrder{}
	}
	out := make([]domain.WorkOrder, 0, len(rows))
	for _, row := range rows {
		order := workOrderFromRow(row)
		r.readCollections(&order)
		out = append(out, order)
	}
	return out
}

// CountWorkOrders counts the work orders matching the filter, ignoring any
// limit or offset: the total a paginated listing reports.
func (r *WorkOrdersRepo) CountWorkOrders(filter WorkOrderFilter) int64 {
	var total int64
	if err := r.workOrdersMatching(filter).Count(&total).Error; err != nil {
		return 0
	}
	return total
}

// NextWorkOrderNumber returns the number the next work order of a project
// gets: one past the highest number the project has.
func (r *WorkOrdersRepo) NextWorkOrderNumber(projectID string) int {
	var highest int
	if err := r.DB.Model(&workOrderRow{}).
		Where("project_id = ?", strings.TrimSpace(projectID)).
		Select("COALESCE(MAX(number), 0)").Scan(&highest).Error; err != nil {
		return 1
	}
	return highest + 1
}

// ClaimWorkOrder claims an open work order for one agent. The swap on the
// version is what keeps the claim single: only the agent that presents the
// current version wins, everybody else is told that the order changed. The
// claim lands on the timeline in the same transaction.
func (r *WorkOrdersRepo) ClaimWorkOrder(id, claimant string, expectedVersion int64) (domain.WorkOrder, error) {
	return r.claim(id, claimant, expectedVersion, nil)
}

// ClaimWorkOrderWithSnapshot claims an open work order and, in the same
// transaction, binds the resource versions and the node snapshot the claim
// locked (D23/D26): from here on the order carries its own baseline.
func (r *WorkOrdersRepo) ClaimWorkOrderWithSnapshot(id, claimant string, expectedVersion int64,
	resources []domain.WorkOrderResource, snapshot *domain.NodeSnapshot) (domain.WorkOrder, error) {
	return r.claim(id, claimant, expectedVersion, &claimBindings{resources: resources, snapshot: snapshot})
}

// claimBindings are the versions a claim locks into the order.
type claimBindings struct {
	resources []domain.WorkOrderResource
	snapshot  *domain.NodeSnapshot
}

func (r *WorkOrdersRepo) claim(id, claimant string, expectedVersion int64, bindings *claimBindings) (domain.WorkOrder, error) {
	id = strings.TrimSpace(id)
	claimant = strings.TrimSpace(claimant)
	if id == "" || claimant == "" {
		return domain.WorkOrder{}, errors.New("work order id and claimant are required")
	}
	now := time.Now().UTC()
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&workOrderRow{}).
			Where("id = ? AND version = ? AND status = ?", id, expectedVersion, domain.WorkOrderOpen).
			Updates(map[string]any{
				"status": domain.WorkOrderClaimed, "claimed_by": claimant,
				"claimed_at": now, "version": expectedVersion + 1, "updated_at": now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrWorkOrderConflict
		}
		var row workOrderRow
		if err := tx.Select("flow_node_id").Where("id = ?", id).Take(&row).Error; err != nil {
			return err
		}
		if bindings != nil {
			if err := writeClaimBindings(tx, id, bindings); err != nil {
				return err
			}
		}
		return appendWorkOrderEvent(tx, id, workflow.ActionClaim, claimant, row.FlowNodeID, "")
	})
	if err != nil {
		return domain.WorkOrder{}, err
	}
	order, found := r.WorkOrder(id)
	if !found {
		return domain.WorkOrder{}, ErrWorkOrderConflict
	}
	return order, nil
}

// writeClaimBindings replaces the resource bindings and the node snapshot of
// an order inside the claim transaction.
func writeClaimBindings(tx *gorm.DB, workOrderID string, bindings *claimBindings) error {
	if err := tx.Where("work_order_id = ?", workOrderID).Delete(&workOrderResourceRow{}).Error; err != nil {
		return err
	}
	for _, item := range bindings.resources {
		row := workOrderResourceRow{
			WorkOrderID: workOrderID, Type: item.Type, ResourceID: item.ID, Version: item.Version,
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
	}
	if err := tx.Where("work_order_id = ?", workOrderID).Delete(&workOrderNodeSnapshotRow{}).Error; err != nil {
		return err
	}
	if bindings.snapshot != nil {
		row := workOrderNodeSnapshotRow{
			WorkOrderID: workOrderID, NodeID: bindings.snapshot.NodeID, Name: bindings.snapshot.Name,
			Type: bindings.snapshot.Type, RolePrompt: bindings.snapshot.RolePrompt,
			NodePrompt: bindings.snapshot.NodePrompt, TaskPrompt: bindings.snapshot.TaskPrompt,
			Acceptance:        string(jsonBytes(bindings.snapshot.Acceptance)),
			Gates:             string(jsonBytes(bindings.snapshot.Gates)),
			RequiredResources: string(jsonBytes(bindings.snapshot.RequiredResources)),
			RemainingGates:    string(jsonBytes(bindings.snapshot.RemainingGates)),
			Created:           timePtr(time.Now().UTC()),
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

// ReviewWorkOrder is the manual gate (D22): approve closes the order, reject
// sends it back to the work. The conclusion is stored with the order and the
// move lands on the timeline, in one transaction.
func (r *WorkOrdersRepo) ReviewWorkOrder(id string, expectedVersion int64, decision, reviewer, note string) (domain.WorkOrder, error) {
	id = strings.TrimSpace(id)
	reviewer = strings.TrimSpace(reviewer)
	if id == "" || reviewer == "" {
		return domain.WorkOrder{}, errors.New("review needs a work order and a reviewer")
	}
	var action string
	switch decision {
	case "approved":
		action = workflow.ActionApprove
	case "rejected":
		action = workflow.ActionReject
	default:
		return domain.WorkOrder{}, fmt.Errorf("%w: unknown review decision %q", workflow.ErrIllegalMove, decision)
	}
	current, found := r.WorkOrder(id)
	if !found {
		return domain.WorkOrder{}, fmt.Errorf("%w: work order %q does not exist", workflow.ErrIllegalMove, id)
	}
	next, err := workflow.NextStatus(current.Status, action)
	if err != nil {
		return domain.WorkOrder{}, err
	}
	now := time.Now().UTC()
	err = r.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&workOrderRow{}).
			Where("id = ? AND version = ?", id, expectedVersion).
			Updates(map[string]any{
				"status": next, "version": expectedVersion + 1, "updated_at": now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrWorkOrderConflict
		}
		if err := upsert(tx, "work_order_reviews", map[string]any{
			"work_order_id": id, "decision": decision, "reviewer": reviewer,
			"note": note, "reviewed_at": timePtr(now),
		}); err != nil {
			return err
		}
		return appendWorkOrderEvent(tx, id, action, reviewer, current.FlowNodeID, note)
	})
	if err != nil {
		return domain.WorkOrder{}, err
	}
	order, found := r.WorkOrder(id)
	if !found {
		return domain.WorkOrder{}, ErrWorkOrderConflict
	}
	return order, nil
}

// TransitionWorkOrder moves a work order along the state machine: it asks
// workflow.NextStatus whether the move is legal, swaps the status with the
// version as the compare-and-swap guard, and writes the event of the move in
// the same transaction. An illegal move is a workflow.ErrIllegalMove; a
// version that is no longer current is ErrWorkOrderConflict.
//
// claim is not accepted here: claiming also sets the holder, and that is
// ClaimWorkOrder's job.
func (r *WorkOrdersRepo) TransitionWorkOrder(id string, expectedVersion int64, action, actor, detail string) (domain.WorkOrder, error) {
	id = strings.TrimSpace(id)
	action = strings.TrimSpace(action)
	actor = strings.TrimSpace(actor)
	if id == "" || action == "" || actor == "" {
		return domain.WorkOrder{}, errors.New("transition needs a work order, an action and an actor")
	}
	if action == workflow.ActionClaim {
		return domain.WorkOrder{}, fmt.Errorf("%w: claim goes through ClaimWorkOrder", workflow.ErrIllegalMove)
	}
	current, found := r.WorkOrder(id)
	if !found {
		return domain.WorkOrder{}, fmt.Errorf("%w: work order %q does not exist", workflow.ErrIllegalMove, id)
	}
	next, err := workflow.NextStatus(current.Status, action)
	if err != nil {
		return domain.WorkOrder{}, err
	}
	now := time.Now().UTC()
	updates := map[string]any{
		"status": next, "version": expectedVersion + 1, "updated_at": now,
	}
	if action == workflow.ActionRelease {
		// Back to the pool: the order has no holder anymore.
		updates["claimed_by"] = ""
		updates["claimed_at"] = nil
	}
	err = r.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&workOrderRow{}).
			Where("id = ? AND version = ?", id, expectedVersion).
			Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrWorkOrderConflict
		}
		return appendWorkOrderEvent(tx, id, action, actor, current.FlowNodeID, detail)
	})
	if err != nil {
		return domain.WorkOrder{}, err
	}
	order, found := r.WorkOrder(id)
	if !found {
		return domain.WorkOrder{}, ErrWorkOrderConflict
	}
	return order, nil
}

// HandoffWorkOrder passes a held work order to another holder: agent A hands
// half-done work to agent B, or a human reassigns it. The status does not
// move; the change of holder lands on the timeline as a handoff event. Only
// a held order (claimed or in_progress) can be handed off.
func (r *WorkOrdersRepo) HandoffWorkOrder(id, newHolder, actor string, expectedVersion int64) (domain.WorkOrder, error) {
	id = strings.TrimSpace(id)
	newHolder = strings.TrimSpace(newHolder)
	actor = strings.TrimSpace(actor)
	if id == "" || newHolder == "" || actor == "" {
		return domain.WorkOrder{}, errors.New("handoff needs a work order, a new holder and an actor")
	}
	now := time.Now().UTC()
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var row workOrderRow
		if err := tx.Where("id = ?", id).Take(&row).Error; err != nil {
			return err
		}
		if row.Status != domain.WorkOrderClaimed && row.Status != domain.WorkOrderInProgress {
			return fmt.Errorf("%w: cannot hand off a work order in status %q", workflow.ErrIllegalMove, row.Status)
		}
		result := tx.Model(&workOrderRow{}).
			Where("id = ? AND version = ?", id, expectedVersion).
			Updates(map[string]any{
				"claimed_by": newHolder, "version": expectedVersion + 1, "updated_at": now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrWorkOrderConflict
		}
		return appendWorkOrderEvent(tx, id, domain.WorkOrderEventHandoff, actor, row.FlowNodeID,
			fmt.Sprintf("%s -> %s", row.ClaimedBy, newHolder))
	})
	if err != nil {
		return domain.WorkOrder{}, err
	}
	order, found := r.WorkOrder(id)
	if !found {
		return domain.WorkOrder{}, ErrWorkOrderConflict
	}
	return order, nil
}

// workOrderFromRow maps a work_orders row onto the domain entity.
func workOrderFromRow(row workOrderRow) domain.WorkOrder {
	order := domain.WorkOrder{
		ID: row.ID, ProjectID: row.ProjectID, Number: row.Number, Title: row.Title,
		Requirement: row.Requirement, IssueID: row.IssueID,
		ParentIssueID: row.ParentIssueID, SourceWorkOrderID: row.SourceWorkOrderID,
		FlowTemplateID: row.FlowTemplateID, FlowTemplateVersion: row.FlowTemplateVersion,
		FlowNodeID: row.FlowNodeID, Status: row.Status, Version: row.Version,
		ClaimedBy: row.ClaimedBy,
	}
	if row.ClaimedAt != nil {
		order.ClaimedAt = *row.ClaimedAt
	}
	if row.Created != nil {
		order.CreatedAt = *row.Created
	}
	if row.Updated != nil {
		order.UpdatedAt = *row.Updated
	}
	_ = jsonUnmarshal([]byte(row.RelatedWorkOrderIDs), &order.RelatedWorkOrderIDs)
	return order
}

// readCollections loads the acceptance conditions, the resource bindings, the
// outputs, the review and the node snapshot of a work order.
func (r *WorkOrdersRepo) readCollections(order *domain.WorkOrder) {
	var acceptance []workOrderAcceptanceRow
	if err := r.DB.Where("work_order_id = ?", order.ID).Order("position ASC").Find(&acceptance).Error; err == nil {
		for _, row := range acceptance {
			order.Acceptance = append(order.Acceptance, domain.AcceptanceItem{
				ID: row.ID, Title: row.Title, Detail: row.Detail, Required: row.Required,
			})
		}
	}
	var resources []workOrderResourceRow
	if err := r.DB.Where("work_order_id = ?", order.ID).Find(&resources).Error; err == nil {
		for _, row := range resources {
			order.Resources = append(order.Resources, domain.WorkOrderResource{
				Type: row.Type, ID: row.ResourceID, Version: row.Version,
			})
		}
	}
	var outputs []workOrderOutputRow
	if err := r.DB.Where("work_order_id = ?", order.ID).Order("position ASC").Find(&outputs).Error; err == nil {
		for _, row := range outputs {
			order.Outputs = append(order.Outputs, domain.WorkOrderOutput{
				Kind: row.Kind, Title: row.Title, URL: row.URL,
			})
		}
	}
	var review workOrderReviewRow
	if err := r.DB.Where("work_order_id = ?", order.ID).Take(&review).Error; err == nil {
		conclusion := &domain.WorkOrderReview{
			Decision: review.Decision, Reviewer: review.Reviewer, Note: review.Note,
		}
		if review.ReviewedAt != nil {
			conclusion.ReviewedAt = *review.ReviewedAt
		}
		order.Review = conclusion
	}
	var snapshot workOrderNodeSnapshotRow
	if err := r.DB.Where("work_order_id = ?", order.ID).Take(&snapshot).Error; err == nil {
		node := &domain.NodeSnapshot{
			NodeID: snapshot.NodeID, Name: snapshot.Name, Type: snapshot.Type,
			RolePrompt: snapshot.RolePrompt, NodePrompt: snapshot.NodePrompt,
			TaskPrompt: snapshot.TaskPrompt,
		}
		_ = jsonUnmarshal([]byte(snapshot.Acceptance), &node.Acceptance)
		_ = jsonUnmarshal([]byte(snapshot.Gates), &node.Gates)
		_ = jsonUnmarshal([]byte(snapshot.RequiredResources), &node.RequiredResources)
		_ = jsonUnmarshal([]byte(snapshot.RemainingGates), &node.RemainingGates)
		order.NodeSnapshot = node
	}
}

// DoneWorkOrdersForTemplate returns the last `limit` done orders of one
// template, newest first. This is the sample window the self-optimization
// loop judges its proposals on (A3).
func (r *WorkOrdersRepo) DoneWorkOrdersForTemplate(templateID string, limit int) []domain.WorkOrder {
	return r.doneWorkOrders(
		r.DB.Where("flow_template_id = ? AND status = ?", strings.TrimSpace(templateID), domain.WorkOrderDone),
		limit,
	)
}

// DoneWorkOrdersForTemplateVersion returns the last `limit` done orders that
// ran one template version and were created after `since` — the observation
// window of an auto-effective proposal.
func (r *WorkOrdersRepo) DoneWorkOrdersForTemplateVersion(templateID string, version int, since time.Time, limit int) []domain.WorkOrder {
	return r.doneWorkOrders(
		r.DB.Where("flow_template_id = ? AND status = ? AND flow_template_version = ? AND created_at >= ?",
			strings.TrimSpace(templateID), domain.WorkOrderDone, version, since),
		limit,
	)
}

func (r *WorkOrdersRepo) doneWorkOrders(query *gorm.DB, limit int) []domain.WorkOrder {
	if limit <= 0 {
		limit = 1
	}
	var ids []string
	if err := query.Model(&workOrderRow{}).Order("updated_at DESC").
		Limit(limit).Pluck("id", &ids).Error; err != nil {
		return []domain.WorkOrder{}
	}
	out := make([]domain.WorkOrder, 0, len(ids))
	for _, id := range ids {
		if order, found := r.WorkOrder(id); found {
			out = append(out, order)
		}
	}
	return out
}
