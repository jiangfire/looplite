package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"looplite/internal/apperr"
	"looplite/internal/domain"
	"looplite/internal/repo"
)

// issuesHandlers serves the requirement pool (plan D20, A5): the issues the
// work orders come from. Reading is open to every caller — an agent looks
// up the issue its work order carries out. Filing, moving and commenting
// are human work: the routes that write answer to a browser session, never
// to a token, and need no platform admin — a requirement is everyday work,
// not platform configuration.
type issuesHandlers struct {
	store *repo.Store
}

func newIssuesHandlers(store *repo.Store) *issuesHandlers {
	return &issuesHandlers{store: store}
}

// issueJSON is the wire form of an issue; the keys follow the contract.
func issueJSON(issue domain.Issue) gin.H {
	return gin.H{
		"id": issue.ID, "projectId": issue.ProjectID, "number": issue.Number,
		"title": issue.Title, "description": issue.Description,
		"status": issue.Status, "assignee": issue.Assignee,
		"version": issue.Version, "createdAt": issue.CreatedAt, "updatedAt": issue.UpdatedAt,
	}
}

// issueActions lists the moves the current status allows, for the buttons of
// the pool page. The set is the ruling: no reopen.
func issueActions(issue domain.Issue) []string {
	switch issue.Status {
	case domain.IssueOpen:
		return []string{"start", "cancel"}
	case domain.IssueInProgress:
		return []string{"done", "cancel"}
	default:
		return []string{}
	}
}

func (h *issuesHandlers) issueJSONWithActions(issue domain.Issue) gin.H {
	out := issueJSON(issue)
	out["actions"] = issueActions(issue)
	return out
}

// list serves GET /api/issues?projectId=&status=&assignee=.
func (h *issuesHandlers) list(c *gin.Context) {
	who := mustCaller(c)
	_ = who
	filter := repo.IssueFilter{
		ProjectID: strings.TrimSpace(c.Query("projectId")),
		Status:    strings.TrimSpace(c.Query("status")),
		Assignee:  strings.TrimSpace(c.Query("assignee")),
		Limit:     listLimitCap,
	}
	// A-PAGE: the pool defaults to one page of listLimitCap; an explicit
	// limit above the cap is refused loudly, never clamped.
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
	issues := h.store.Issues(filter)
	out := make([]gin.H, 0, len(issues))
	for _, issue := range issues {
		out = append(out, issueJSON(issue))
	}
	// total is the full filtered count (A-PAGE), not the page size.
	total := h.store.CountIssues(filter)
	c.JSON(http.StatusOK, gin.H{
		"issues":  out,
		"total":   total,
		"hasMore": int64(filter.Offset+len(issues)) < total,
	})
}

// show serves GET /api/issues/:id: the issue, its thread and its timeline.
func (h *issuesHandlers) show(c *gin.Context) {
	who := mustCaller(c)
	_ = who
	issue, found := h.store.Issue(c.Param("id"))
	if !found {
		fail(c, apperr.New(apperr.NotFound, fmt.Sprintf("issue %q does not exist", c.Param("id"))))
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"issue":    h.issueJSONWithActions(issue),
		"comments": h.store.IssueComments(issue.ID),
		"events":   h.store.IssueEvents(issue.ID),
	})
}

// issueCreateBody is the filing form of the pool.
type issueCreateBody struct {
	ProjectID   string `json:"projectId"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Assignee    string `json:"assignee"`
}

// create serves POST /api/issues.
func (h *issuesHandlers) create(c *gin.Context) {
	var body issueCreateBody
	if !decodeJSON(c, &body) {
		return
	}
	projectID := strings.TrimSpace(body.ProjectID)
	title := strings.TrimSpace(body.Title)
	if refuseTooLongID(c, "projectId", projectID, domain.ProjectIDWidth) ||
		refuseTooLongID(c, "title", title, domain.TitleWidth) ||
		refuseTooLongID(c, "assignee", strings.TrimSpace(body.Assignee), domain.LoginNameWidth) {
		return
	}
	if projectID == "" || title == "" {
		fail(c, apperr.New(apperr.Invalid, "projectId and title are required"))
		return
	}
	if _, found := h.store.Project(projectID); !found {
		fail(c, apperr.New(apperr.NotFound, fmt.Sprintf("project %q does not exist", projectID)))
		return
	}
	issue := domain.Issue{
		ProjectID:   projectID,
		Number:      h.store.NextIssueNumber(projectID),
		Title:       title,
		Description: body.Description,
		Status:      domain.IssueOpen,
		Assignee:    strings.TrimSpace(body.Assignee),
		Version:     1,
	}
	saved, err := h.store.PutIssue(issue)
	if err != nil {
		failErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"issue": h.issueJSONWithActions(saved)})
}

// issuePatchBody is an edit or a move of one issue. The expectedVersion is
// the CAS guard; the optional pointers edit only the fields they carry, an
// empty string clears the field.
type issuePatchBody struct {
	ExpectedVersion int64   `json:"expectedVersion" binding:"required"`
	Title           *string `json:"title"`
	Description     *string `json:"description"`
	Assignee        *string `json:"assignee"`
	Status          *string `json:"status"`
}

// patch serves PATCH /api/issues/:id. One call either edits the writable
// fields or moves the status, never both: mixing the two in one request
// would make the CAS guard lie about which change won.
func (h *issuesHandlers) patch(c *gin.Context) {
	who := mustCaller(c)
	var body issuePatchBody
	if !decodeJSON(c, &body) {
		return
	}
	issue, found := h.store.Issue(c.Param("id"))
	if !found {
		fail(c, apperr.New(apperr.NotFound, fmt.Sprintf("issue %q does not exist", c.Param("id"))))
		return
	}
	if issue.Version != body.ExpectedVersion {
		failErr(c, repo.ErrIssueConflict)
		return
	}
	if body.Status != nil {
		if body.Title != nil || body.Description != nil || body.Assignee != nil {
			fail(c, apperr.New(apperr.Invalid, "a move carries no field edits"))
			return
		}
		to := strings.TrimSpace(*body.Status)
		if !domain.LegalIssueMove(issue.Status, to) {
			fail(c, apperr.New(apperr.Invalid, fmt.Sprintf("an %s issue cannot move to %s", issue.Status, to)))
			return
		}
		updated, err := h.store.TransitionIssue(issue.ID, issue.Status, to, issue.Version, who.LoginName)
		if err != nil {
			failErr(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"issue": h.issueJSONWithActions(updated)})
		return
	}
	if body.Title != nil {
		if refuseTooLongID(c, "title", strings.TrimSpace(*body.Title), domain.TitleWidth) {
			return
		}
	}
	if body.Assignee != nil {
		if refuseTooLongID(c, "assignee", strings.TrimSpace(*body.Assignee), domain.LoginNameWidth) {
			return
		}
	}
	updated, err := h.store.EditIssue(issue.ID, issue.Version, body.Title, body.Description, body.Assignee)
	if err != nil {
		failErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"issue": h.issueJSONWithActions(updated)})
}

// issueCommentBody is one message of the thread.
type issueCommentBody struct {
	Body string `json:"body"`
}

// comment serves POST /api/issues/:id/comments.
func (h *issuesHandlers) comment(c *gin.Context) {
	who := mustCaller(c)
	var body issueCommentBody
	if !decodeJSON(c, &body) {
		return
	}
	if strings.TrimSpace(body.Body) == "" {
		fail(c, apperr.New(apperr.Invalid, "comment body is required"))
		return
	}
	issue, found := h.store.Issue(c.Param("id"))
	if !found {
		fail(c, apperr.New(apperr.NotFound, fmt.Sprintf("issue %q does not exist", c.Param("id"))))
		return
	}
	comment, err := h.store.AddIssueComment(domain.IssueComment{
		IssueID:    issue.ID,
		Author:     who.LoginName,
		AuthorKind: domain.CommentAuthorHuman,
		Body:       body.Body,
	})
	if err != nil {
		failErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"comment": comment})
}
