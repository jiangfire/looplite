package repo

import (
	"errors"
	"strings"
	"time"

	"looplite/internal/domain"

	"gorm.io/gorm"
)

// ErrWorkOrderConflict reports that the work order changed under the caller's
// feet: another agent claimed it first, or a write-back ran with a version
// that is no longer current.
var ErrWorkOrderConflict = errors.New("work order was changed by someone else")

// WorkOrdersRepo owns the work orders: the unit the platform hands out.
type WorkOrdersRepo struct {
	*deps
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
	query := r.DB.Order("number ASC")
	if projectID = strings.TrimSpace(projectID); projectID != "" {
		query = query.Where("project_id = ?", projectID)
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

// ClaimWorkOrder claims an open work order for one agent. The swap on the
// version is what keeps the claim single: only the agent that presents the
// current version wins, everybody else is told that the order changed.
func (r *WorkOrdersRepo) ClaimWorkOrder(id, claimant string, expectedVersion int64) (domain.WorkOrder, error) {
	id = strings.TrimSpace(id)
	claimant = strings.TrimSpace(claimant)
	if id == "" || claimant == "" {
		return domain.WorkOrder{}, errors.New("work order id and claimant are required")
	}
	now := time.Now().UTC()
	result := r.DB.Model(&workOrderRow{}).
		Where("id = ? AND version = ? AND status = ?", id, expectedVersion, domain.WorkOrderOpen).
		Updates(map[string]any{
			"status": domain.WorkOrderClaimed, "claimed_by": claimant,
			"claimed_at": now, "version": expectedVersion + 1, "updated_at": now,
		})
	if result.Error != nil {
		return domain.WorkOrder{}, result.Error
	}
	if result.RowsAffected == 0 {
		return domain.WorkOrder{}, ErrWorkOrderConflict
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
		_ = jsonUnmarshal([]byte(snapshot.RequiredResources), &node.RequiredResources)
		_ = jsonUnmarshal([]byte(snapshot.RemainingGates), &node.RemainingGates)
		order.NodeSnapshot = node
	}
}
