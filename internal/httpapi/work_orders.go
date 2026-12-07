package httpapi

// The work order routes: the board the humans see and the loop the agents
// run. Both read and write the same store; the compare-and-swap version is
// the concurrency contract on every write.

import (
	"net/http"
	"strconv"
	"strings"

	"looplite/internal/apperr"
	"looplite/internal/domain"
	"looplite/internal/repo"
	"looplite/internal/workflow"

	"github.com/gin-gonic/gin"
)

// workOrdersHandlers serves the work order domain.
type workOrdersHandlers struct {
	store *repo.Store
}

// listLimitCap is the page ceiling of every paginated listing (A-PAGE). An
// explicit limit above it is refused with 400, not clamped; leaving the
// parameter out keeps the listing unbounded, which is how the board reads
// its counts.
const listLimitCap = 200

func newWorkOrdersHandlers(store *repo.Store) *workOrdersHandlers {
	return &workOrdersHandlers{store: store}
}

// workOrderPatch is the body of PATCH /api/work-orders/{id}. With an action
// it is the agent's write-back; without one it is the human's edit of the
// requirement side.
type workOrderPatch struct {
	ExpectedVersion   int64                     `json:"expectedVersion"`
	Action            string                    `json:"action"`
	Body              string                    `json:"body"`
	Comment           string                    `json:"comment"`
	Mentions          []string                  `json:"mentions"`
	Outputs           []domain.WorkOrderOutput  `json:"outputs"`
	AcceptanceResults []domain.AcceptanceResult `json:"acceptanceResults"`
	Title             string                    `json:"title"`
	Requirement       *string                   `json:"requirement"`
	Acceptance        []domain.AcceptanceItem   `json:"acceptance"`
}

// list answers the work order board. The filters of 规格五 narrow the list;
// mentionsMe and assignedToMe are the pull-based notification flags (D24).
func (h *workOrdersHandlers) list(c *gin.Context) {
	who := mustCaller(c)
	filter := repo.WorkOrderFilter{
		ProjectID:      c.Query("projectId"),
		Status:         c.Query("status"),
		FlowTemplateID: c.Query("flowTemplateId"),
		IssueID:        c.Query("issueId"),
	}
	if truthy(c.Query("assignedToMe")) {
		filter.ClaimedBy = who.LoginName
	}
	if truthy(c.Query("mentionsMe")) {
		filter.IDs = h.store.WorkOrderIDsMentioning(who.LoginName)
	}
	if raw := c.Query("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 0 {
			fail(c, apperr.New(apperr.Invalid, "limit must be a non-negative integer"))
			return
		}
		if limit > listLimitCap {
			fail(c, apperr.Newf(apperr.Invalid, "limit must not exceed %d", listLimitCap))
			return
		}
		filter.Limit = limit
	}
	if raw := c.Query("offset"); raw != "" {
		offset, err := strconv.Atoi(raw)
		if err != nil || offset < 0 {
			fail(c, apperr.New(apperr.Invalid, "offset must be a non-negative integer"))
			return
		}
		filter.Offset = offset
	}
	orders := h.store.WorkOrdersFiltered(filter)
	mentioned := map[string]bool{}
	for _, id := range h.store.WorkOrderIDsMentioning(who.LoginName) {
		mentioned[id] = true
	}
	out := make([]gin.H, 0, len(orders))
	for _, order := range orders {
		out = append(out, orderJSON(order, who, mentioned[order.ID]))
	}
	// total is the full filtered count (A-PAGE), not the page size: on an
	// unbounded read len(orders) == total still holds, so the board's counts
	// keep working.
	total := h.store.CountWorkOrders(filter)
	c.JSON(http.StatusOK, gin.H{
		"orders":  out,
		"total":   total,
		"hasMore": int64(filter.Offset+len(orders)) < total,
	})
}

// create opens a work order. With a flow template the order locks the current
// template version and its acceptance conditions are the union of the
// conditions the template declares on its nodes: the whole flow's definition
// of done, judged one by one at the manual gate.
func (h *workOrdersHandlers) create(c *gin.Context) {
	who := mustCaller(c)
	var body struct {
		ProjectID           string                  `json:"projectId"`
		Title               string                  `json:"title"`
		Requirement         string                  `json:"requirement"`
		IssueID             string                  `json:"issueId"`
		ParentIssueID       string                  `json:"parentIssueId"`
		SourceWorkOrderID   string                  `json:"sourceWorkOrderId"`
		RelatedWorkOrderIDs []string                `json:"relatedWorkOrderIds"`
		FlowTemplateID      string                  `json:"flowTemplateId"`
		Acceptance          []domain.AcceptanceItem `json:"acceptance"`
	}
	if !decodeJSON(c, &body) {
		return
	}
	// The ids and the bounded strings the caller gives are refused here, so
	// both databases answer the same way (see id_limits.go).
	if refuseTooLongID(c, "projectId", strings.TrimSpace(body.ProjectID), domain.ProjectIDWidth) ||
		refuseTooLongID(c, "title", strings.TrimSpace(body.Title), domain.TitleWidth) ||
		refuseTooLongID(c, "issueId", strings.TrimSpace(body.IssueID), domain.ReferenceIDWidth) ||
		refuseTooLongID(c, "parentIssueId", strings.TrimSpace(body.ParentIssueID), domain.ReferenceIDWidth) ||
		refuseTooLongID(c, "sourceWorkOrderId", strings.TrimSpace(body.SourceWorkOrderID), domain.ReferenceIDWidth) ||
		refuseTooLongID(c, "flowTemplateId", strings.TrimSpace(body.FlowTemplateID), domain.FlowTemplateIDWidth) ||
		refuseTooLongAcceptance(c, body.Acceptance) {
		return
	}
	if strings.TrimSpace(body.ProjectID) == "" || strings.TrimSpace(body.Title) == "" {
		fail(c, apperr.New(apperr.Invalid, "projectId and title are required"))
		return
	}
	// A work order belongs to a project from the registry (A5): the caller
	// names one that exists, a typo is refused instead of splitting the
	// board in two.
	projectID := strings.TrimSpace(body.ProjectID)
	if _, found := h.store.Project(projectID); !found {
		fail(c, apperr.Newf(apperr.NotFound, "project %q does not exist", projectID))
		return
	}
	order := domain.WorkOrder{
		ID:                  repo.NewWorkOrderID(),
		ProjectID:           projectID,
		Title:               strings.TrimSpace(body.Title),
		Requirement:         body.Requirement,
		IssueID:             strings.TrimSpace(body.IssueID),
		ParentIssueID:       strings.TrimSpace(body.ParentIssueID),
		SourceWorkOrderID:   strings.TrimSpace(body.SourceWorkOrderID),
		RelatedWorkOrderIDs: body.RelatedWorkOrderIDs,
		Acceptance:          body.Acceptance,
		Status:              domain.WorkOrderOpen,
		Version:             1,
	}
	if templateID := strings.TrimSpace(body.FlowTemplateID); templateID != "" {
		def, found := h.store.FlowTemplate(templateID)
		if !found {
			fail(c, apperr.Newf(apperr.NotFound, "flow template %q does not exist", templateID))
			return
		}
		entry, err := workflow.EntryNode(def)
		if err != nil {
			failErr(c, err)
			return
		}
		acceptance, err := workflow.FlowAcceptance(def)
		if err != nil {
			failErr(c, err)
			return
		}
		order.FlowTemplateID = def.ID
		order.FlowTemplateVersion = def.Version
		order.FlowNodeID = entry.ID
		order.Acceptance = acceptance
	}
	order.Number = h.store.NextWorkOrderNumber(order.ProjectID)
	if err := h.store.PutWorkOrder(order); err != nil {
		failErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"workOrder": orderJSON(order, who, false)})
}

// get answers one work order with its whole collaboration surface.
func (h *workOrdersHandlers) get(c *gin.Context) {
	who := mustCaller(c)
	order, found := h.store.WorkOrder(c.Param("id"))
	if !found {
		fail(c, apperr.Newf(apperr.NotFound, "work order %q does not exist", c.Param("id")))
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"workOrder":         orderJSON(order, who, h.mentioned(order.ID, who)),
		"comments":          h.store.WorkOrderComments(order.ID),
		"events":            h.store.WorkOrderEvents(order.ID),
		"acceptanceResults": h.store.AcceptanceResults(order.ID),
		"watchers":          h.store.WorkOrderWatchers(order.ID),
	})
}

// claim hands an open work order to the caller, locking the resource versions
// and the node snapshot of the template version the order was created with.
// A claimant field lets a human claim on behalf of somebody; on a held order
// it hands the order over (改派).
func (h *workOrdersHandlers) claim(c *gin.Context) {
	who := mustCaller(c)
	var body struct {
		ExpectedVersion int64  `json:"expectedVersion"`
		Claimant        string `json:"claimant"`
	}
	if !decodeJSON(c, &body) {
		return
	}
	order, found := h.store.WorkOrder(c.Param("id"))
	if !found {
		fail(c, apperr.Newf(apperr.NotFound, "work order %q does not exist", c.Param("id")))
		return
	}
	claimant := strings.TrimSpace(body.Claimant)
	// A claimant that does not fit the holder column is refused here, so
	// both databases answer the same way (see id_limits.go). An empty one
	// falls back to the caller's own login, which the sign-in already
	// bounds.
	if claimant != "" && refuseTooLongID(c, "claimant", claimant, domain.ClaimantWidth) {
		return
	}
	if claimant != "" && claimant != who.LoginName && !who.Human {
		fail(c, apperr.New(apperr.Forbidden, "claiming on behalf of somebody else is a human action"))
		return
	}
	if claimant == "" {
		claimant = who.LoginName
	}

	switch order.Status {
	case domain.WorkOrderClaimed, domain.WorkOrderInProgress:
		// A held order changes hands, it is not claimed again.
		if claimant == order.ClaimedBy {
			fail(c, apperr.Newf(apperr.Conflict, "the order is already held by %q", claimant))
			return
		}
		handed, err := h.store.HandoffWorkOrder(order.ID, claimant, who.LoginName, body.ExpectedVersion)
		if err != nil {
			failErr(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"workOrder": orderJSON(handed, who, false), "version": handed.Version})
		return
	case domain.WorkOrderOpen:
	default:
		fail(c, apperr.Newf(apperr.Conflict, "a %s work order cannot be claimed", order.Status))
		return
	}

	// The claim locks the baseline: the node snapshot and the resource
	// versions of the template version the order was created with.
	var resources []domain.WorkOrderResource
	var snapshot *domain.NodeSnapshot
	if order.FlowTemplateID != "" {
		def, found := h.store.FlowTemplateAt(order.FlowTemplateID, order.FlowTemplateVersion)
		if !found {
			fail(c, apperr.Newf(apperr.NotFound,
				"flow template %q version %d does not exist", order.FlowTemplateID, order.FlowTemplateVersion))
			return
		}
		built, err := workflow.BuildNodeSnapshot(def, order.FlowNodeID, h.store.ResolveCurrentVersion)
		if err != nil {
			failErr(c, err)
			return
		}
		snapshot = built
		for _, ref := range built.RequiredResources {
			resources = append(resources, domain.WorkOrderResource{
				Type: ref.Type, ID: ref.ID, Version: ref.Version,
			})
		}
	}
	claimed, err := h.store.ClaimWorkOrderWithSnapshot(order.ID, claimant, body.ExpectedVersion, resources, snapshot)
	if err != nil {
		failErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"workOrder": orderJSON(claimed, who, false), "version": claimed.Version})
}

// patch is the agent's write-back and the human's edit in one route. With an
// action it drives the state machine and the collaboration surface; without
// one a human edits the requirement side of the order.
func (h *workOrdersHandlers) patch(c *gin.Context) {
	who := mustCaller(c)
	var body workOrderPatch
	if !decodeJSON(c, &body) {
		return
	}
	order, found := h.store.WorkOrder(c.Param("id"))
	if !found {
		fail(c, apperr.Newf(apperr.NotFound, "work order %q does not exist", c.Param("id")))
		return
	}
	if strings.TrimSpace(body.Action) == "" {
		h.edit(c, who, order, body)
		return
	}
	h.act(c, who, order, body)
}

// edit changes the requirement side of an order: title, requirement text and
// the acceptance conditions. A human action; the locked baseline of a claimed
// order (snapshot, resources) stays untouched.
func (h *workOrdersHandlers) edit(c *gin.Context, who caller, order domain.WorkOrder, body workOrderPatch) {
	if !who.Human {
		fail(c, apperr.New(apperr.Forbidden, "editing the requirement is a human action"))
		return
	}
	if order.Status == domain.WorkOrderDone || order.Status == domain.WorkOrderCancelled {
		fail(c, apperr.Newf(apperr.Conflict, "a %s work order takes no edits", order.Status))
		return
	}
	if refuseTooLongAcceptance(c, body.Acceptance) {
		return
	}
	// An empty title changes nothing, so it is not measured; a title that
	// does not fit the column is refused before it is stored.
	if title := strings.TrimSpace(body.Title); title != "" {
		if refuseTooLongID(c, "title", title, domain.TitleWidth) {
			return
		}
		order.Title = title
	}
	if body.Requirement != nil {
		order.Requirement = *body.Requirement
	}
	if body.Acceptance != nil {
		order.Acceptance = body.Acceptance
	}
	updated, err := h.store.PutWorkOrderGuarded(order, body.ExpectedVersion)
	if err != nil {
		failErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"workOrder": orderJSON(updated, who, false), "version": updated.Version})
}

// act drives one write-back action of the agent holding the order.
func (h *workOrdersHandlers) act(c *gin.Context, who caller, order domain.WorkOrder, body workOrderPatch) {
	action := strings.TrimSpace(body.Action)
	// The work loop belongs to the holder: nobody else moves the order.
	if order.ClaimedBy != who.LoginName {
		fail(c, apperr.Newf(apperr.Forbidden, "the order is held by %q", order.ClaimedBy))
		return
	}
	switch action {
	case workflow.ActionStart, workflow.ActionProgress, workflow.ActionBlock,
		workflow.ActionUnblock, workflow.ActionRelease:
		moved, err := h.store.TransitionWorkOrder(order.ID, body.ExpectedVersion, action, who.LoginName, body.Body)
		if err != nil {
			failErr(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"workOrder": orderJSON(moved, who, false), "version": moved.Version})
	case "comment":
		if !h.versionMatches(c, order, body.ExpectedVersion) {
			return
		}
		comment := body.Comment
		if comment == "" {
			comment = body.Body
		}
		stored, err := h.store.AddWorkOrderComment(domain.WorkOrderComment{
			WorkOrderID: order.ID, Author: who.LoginName, AuthorKind: authorKind(who),
			Body: comment, Mentions: body.Mentions,
		})
		if err != nil {
			failErr(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"comment": stored, "version": order.Version})
	case "output":
		if len(body.Outputs) == 0 {
			fail(c, apperr.New(apperr.Invalid, "output action needs outputs"))
			return
		}
		if refuseTooLongOutputs(c, body.Outputs) {
			return
		}
		order.Outputs = append(order.Outputs, body.Outputs...)
		updated, err := h.store.PutWorkOrderGuarded(order, body.ExpectedVersion)
		if err != nil {
			failErr(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"workOrder": orderJSON(updated, who, false), "version": updated.Version})
	case "acceptance":
		if refuseTooLongResults(c, body.AcceptanceResults) {
			return
		}
		if !h.versionMatches(c, order, body.ExpectedVersion) {
			return
		}
		if len(body.AcceptanceResults) == 0 {
			fail(c, apperr.New(apperr.Invalid, "acceptance action needs acceptanceResults"))
			return
		}
		if err := h.store.PutAcceptanceResults(order.ID, domain.AcceptanceJudgeAgent, body.AcceptanceResults); err != nil {
			failErr(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"acceptanceResults": h.store.AcceptanceResults(order.ID), "version": order.Version})
	default:
		fail(c, apperr.Newf(apperr.Invalid, "unknown action %q", action))
	}
}

// versionMatches refuses the write when the caller's version is stale.
func (h *workOrdersHandlers) versionMatches(c *gin.Context, order domain.WorkOrder, expected int64) bool {
	if order.Version != expected {
		failErr(c, repo.ErrWorkOrderConflict)
		return false
	}
	return true
}

// comments appends to the discussion thread of an order.
func (h *workOrdersHandlers) comments(c *gin.Context) {
	who := mustCaller(c)
	var body struct {
		Body     string   `json:"body"`
		Mentions []string `json:"mentions"`
	}
	if !decodeJSON(c, &body) {
		return
	}
	if _, found := h.store.WorkOrder(c.Param("id")); !found {
		fail(c, apperr.Newf(apperr.NotFound, "work order %q does not exist", c.Param("id")))
		return
	}
	comment, err := h.store.AddWorkOrderComment(domain.WorkOrderComment{
		WorkOrderID: c.Param("id"), Author: who.LoginName, AuthorKind: authorKind(who),
		Body: body.Body, Mentions: body.Mentions,
	})
	if err != nil {
		failErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"comment": comment})
}

// outputs appends delivered artifacts to an order.
func (h *workOrdersHandlers) outputs(c *gin.Context) {
	who := mustCaller(c)
	var body struct {
		ExpectedVersion int64                    `json:"expectedVersion"`
		Outputs         []domain.WorkOrderOutput `json:"outputs"`
	}
	if !decodeJSON(c, &body) {
		return
	}
	order, found := h.store.WorkOrder(c.Param("id"))
	if !found {
		fail(c, apperr.Newf(apperr.NotFound, "work order %q does not exist", c.Param("id")))
		return
	}
	if len(body.Outputs) == 0 {
		fail(c, apperr.New(apperr.Invalid, "outputs are required"))
		return
	}
	if refuseTooLongOutputs(c, body.Outputs) {
		return
	}
	order.Outputs = append(order.Outputs, body.Outputs...)
	updated, err := h.store.PutWorkOrderGuarded(order, body.ExpectedVersion)
	if err != nil {
		failErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"workOrder": orderJSON(updated, who, false), "version": updated.Version})
}

// submit sends an order to the manual gate. The agent files its
// self-evaluation of the acceptance conditions with the submission (D22).
func (h *workOrdersHandlers) submit(c *gin.Context) {
	who := mustCaller(c)
	var body struct {
		ExpectedVersion   int64                     `json:"expectedVersion"`
		AcceptanceResults []domain.AcceptanceResult `json:"acceptanceResults"`
	}
	if !decodeJSON(c, &body) {
		return
	}
	if refuseTooLongResults(c, body.AcceptanceResults) {
		return
	}
	order, found := h.store.WorkOrder(c.Param("id"))
	if !found {
		fail(c, apperr.Newf(apperr.NotFound, "work order %q does not exist", c.Param("id")))
		return
	}
	if order.ClaimedBy != who.LoginName {
		fail(c, apperr.Newf(apperr.Forbidden, "the order is held by %q", order.ClaimedBy))
		return
	}
	// Every required condition needs the agent's verdict before the human
	// spends time on the gate.
	judged := map[string]bool{}
	for _, result := range body.AcceptanceResults {
		judged[result.AcceptanceID] = true
	}
	for _, item := range order.Acceptance {
		if item.Required && !judged[item.ID] {
			fail(c, apperr.Newf(apperr.Invalid, "acceptance condition %q has no self-evaluation", item.ID))
			return
		}
	}
	// The self-evaluation is replaceable, so filing it before the transition
	// is safe: a lost race leaves the verdicts of the retrying agent, not a
	// half-written review.
	if len(body.AcceptanceResults) > 0 {
		if err := h.store.PutAcceptanceResults(order.ID, domain.AcceptanceJudgeAgent, body.AcceptanceResults); err != nil {
			failErr(c, err)
			return
		}
	}
	moved, err := h.store.TransitionWorkOrder(order.ID, body.ExpectedVersion, workflow.ActionSubmit, who.LoginName, "")
	if err != nil {
		failErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"workOrder": orderJSON(moved, who, false), "version": moved.Version})
}

// review is the manual gate (D22): a human approves or rejects and judges the
// acceptance conditions one by one; a rejection lands in the discussion
// thread. The route answers to browser sessions only.
func (h *workOrdersHandlers) review(c *gin.Context) {
	who := mustCaller(c)
	var body struct {
		ExpectedVersion   int64                     `json:"expectedVersion"`
		Decision          string                    `json:"decision"`
		Note              string                    `json:"note"`
		AcceptanceResults []domain.AcceptanceResult `json:"acceptanceResults"`
	}
	if !decodeJSON(c, &body) {
		return
	}
	if refuseTooLongResults(c, body.AcceptanceResults) {
		return
	}
	order, found := h.store.WorkOrder(c.Param("id"))
	if !found {
		fail(c, apperr.Newf(apperr.NotFound, "work order %q does not exist", c.Param("id")))
		return
	}
	decision := strings.TrimSpace(body.Decision)
	if decision != "approve" && decision != "reject" {
		fail(c, apperr.New(apperr.Invalid, `decision must be "approve" or "reject"`))
		return
	}
	if len(body.AcceptanceResults) > 0 {
		if err := h.store.PutAcceptanceResults(order.ID, domain.AcceptanceJudgeHuman, body.AcceptanceResults); err != nil {
			failErr(c, err)
			return
		}
	}
	conclusion := "approved"
	if decision == "reject" {
		conclusion = "rejected"
	}
	moved, err := h.store.ReviewWorkOrder(order.ID, body.ExpectedVersion, conclusion, who.LoginName, body.Note)
	if err != nil {
		failErr(c, err)
		return
	}
	// The rejection opinion reaches the discussion thread, so the agent reads
	// why its work came back.
	if decision == "reject" && strings.TrimSpace(body.Note) != "" {
		if _, err := h.store.AddWorkOrderComment(domain.WorkOrderComment{
			WorkOrderID: order.ID, Author: who.LoginName, AuthorKind: domain.CommentAuthorHuman,
			Body: body.Note,
		}); err != nil {
			failErr(c, err)
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"workOrder": orderJSON(moved, who, false), "version": moved.Version})
}

// watchers follows or unfollows an order for the caller.
func (h *workOrdersHandlers) watchers(c *gin.Context) {
	who := mustCaller(c)
	var body struct {
		Watch bool `json:"watch"`
	}
	if !decodeJSON(c, &body) {
		return
	}
	if _, found := h.store.WorkOrder(c.Param("id")); !found {
		fail(c, apperr.Newf(apperr.NotFound, "work order %q does not exist", c.Param("id")))
		return
	}
	var err error
	if body.Watch {
		err = h.store.WatchWorkOrder(c.Param("id"), who.LoginName)
	} else {
		err = h.store.UnwatchWorkOrder(c.Param("id"), who.LoginName)
	}
	if err != nil {
		failErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"watchers": h.store.WorkOrderWatchers(c.Param("id"))})
}

// mentioned reports whether the order's thread mentions the caller.
func (h *workOrdersHandlers) mentioned(workOrderID string, who caller) bool {
	for _, id := range h.store.WorkOrderIDsMentioning(who.LoginName) {
		if id == workOrderID {
			return true
		}
	}
	return false
}

// orderJSON renders an order for the exits, with the pull-based notification
// flags of the caller (D24) and the actions the state machine accepts.
func orderJSON(order domain.WorkOrder, who caller, mentioned bool) gin.H {
	return gin.H{
		"id": order.ID, "projectId": order.ProjectID, "number": order.Number,
		"title": order.Title, "requirement": order.Requirement,
		"issueId": order.IssueID, "parentIssueId": order.ParentIssueID,
		"sourceWorkOrderId": order.SourceWorkOrderID, "relatedWorkOrderIds": order.RelatedWorkOrderIDs,
		"flowTemplateId": order.FlowTemplateID, "flowTemplateVersion": order.FlowTemplateVersion,
		"flowNodeId": order.FlowNodeID, "nodeSnapshot": order.NodeSnapshot,
		"resources": order.Resources, "acceptance": order.Acceptance,
		"status": order.Status, "version": order.Version,
		"claimedBy": order.ClaimedBy, "claimedAt": order.ClaimedAt,
		"outputs": order.Outputs, "review": order.Review,
		"createdAt": order.CreatedAt, "updatedAt": order.UpdatedAt,
		"assignedToMe": who.LoginName != "" && order.ClaimedBy == who.LoginName,
		"mentionsMe":   mentioned,
		"actions":      workflow.Actions(order.Status),
	}
}

// authorKind maps the credential kind onto the comment author kind.
func authorKind(who caller) string {
	if who.Human {
		return domain.CommentAuthorHuman
	}
	return domain.CommentAuthorAgent
}

// truthy reads a boolean query flag.
func truthy(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
