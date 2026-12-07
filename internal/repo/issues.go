package repo

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"looplite/internal/domain"
)

// ErrIssueConflict is the CAS refusal: the issue moved while the caller was
// looking at an older version of it.
var ErrIssueConflict = errors.New("issue conflict")

// IssuesRepo owns the issues: the entries of the requirement pool the work
// orders come from (plan D20, A5). Filing, moving and commenting are human
// work; a work order an agent claims may point back at the issue that asked
// for it.
type IssuesRepo struct {
	*deps
	projects *ProjectsRepo
}

// PutIssue writes an issue. The write is checked at the door: an issue
// names an existing project and carries a title, or it is not stored. An
// issue without an id gets one minted — the saved issue comes back with
// the minted id and the stored moments filled in. An existing issue keeps
// its creation moment and its number.
func (r *IssuesRepo) PutIssue(issue domain.Issue) (domain.Issue, error) {
	id := strings.TrimSpace(issue.ID)
	if id == "" {
		id = newCollabID("issue")
		issue.ID = id
	}
	if strings.TrimSpace(issue.Title) == "" {
		return domain.Issue{}, errors.New("issue title is required")
	}
	issue.ProjectID = strings.TrimSpace(issue.ProjectID)
	if issue.ProjectID == "" {
		return domain.Issue{}, errors.New("issue project is required")
	}
	if _, found := r.projects.Project(issue.ProjectID); !found {
		return domain.Issue{}, fmt.Errorf("issue %s: project %q does not exist", id, issue.ProjectID)
	}
	if issue.Status == "" {
		issue.Status = domain.IssueOpen
	}
	if issue.Version < 1 {
		issue.Version = 1
	}
	now := time.Now().UTC()
	if issue.CreatedAt.IsZero() {
		issue.CreatedAt = now
	}
	issue.UpdatedAt = now
	if err := upsert(r.DB, "issues", map[string]any{
		"id": id, "project_id": issue.ProjectID, "number": issue.Number,
		"title": strings.TrimSpace(issue.Title), "description": issue.Description,
		"status": issue.Status, "assignee": strings.TrimSpace(issue.Assignee),
		"version": issue.Version, "created_at": r.preserveIssueCreatedAt(id, issue.CreatedAt),
		"updated_at": timePtr(now),
	}); err != nil {
		return domain.Issue{}, err
	}
	return issue, nil
}

// Issue returns the issue with the given id.
func (r *IssuesRepo) Issue(id string) (domain.Issue, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return domain.Issue{}, false
	}
	var row issueRow
	if err := r.DB.Where("id = ?", id).Take(&row).Error; err != nil {
		return domain.Issue{}, false
	}
	return issueFromRow(row), true
}

// IssueFilter narrows an issue listing. The empty value lists everything.
type IssueFilter struct {
	ProjectID string
	Status    string
	Assignee  string
	// Limit and Offset page the listing (A-PAGE). Limit 0 means "no cap";
	// the HTTP layer defaults the pool to 200 and refuses larger limits.
	Limit  int
	Offset int
}

// issuesMatching applies the filter's WHERE conditions. The listing and the
// count share this builder so a page and its total can never disagree.
func (r *IssuesRepo) issuesMatching(filter IssueFilter) *gorm.DB {
	query := r.DB.Model(&issueRow{})
	if filter.ProjectID != "" {
		query = query.Where("project_id = ?", filter.ProjectID)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.Assignee != "" {
		query = query.Where("assignee = ?", filter.Assignee)
	}
	return query
}

// Issues returns the issues matching the filter, newest first: the pool is
// read top-down and the entries just filed are the ones to look at.
func (r *IssuesRepo) Issues(filter IssueFilter) []domain.Issue {
	query := r.issuesMatching(filter)
	if filter.Limit > 0 {
		query = query.Limit(filter.Limit)
	}
	if filter.Offset > 0 {
		query = query.Offset(filter.Offset)
	}
	var rows []issueRow
	if err := query.Order("created_at DESC, id DESC").Find(&rows).Error; err != nil {
		return []domain.Issue{}
	}
	out := make([]domain.Issue, 0, len(rows))
	for _, row := range rows {
		out = append(out, issueFromRow(row))
	}
	return out
}

// CountIssues counts the issues matching the filter, ignoring any limit or
// offset: the total a paginated listing reports.
func (r *IssuesRepo) CountIssues(filter IssueFilter) int64 {
	var total int64
	if err := r.issuesMatching(filter).Count(&total).Error; err != nil {
		return 0
	}
	return total
}

// NextIssueNumber returns the number the next issue of a project gets: one
// past the highest number the project has.
func (r *IssuesRepo) NextIssueNumber(projectID string) int {
	var highest int
	if err := r.DB.Model(&issueRow{}).
		Where("project_id = ?", strings.TrimSpace(projectID)).
		Select("COALESCE(MAX(number), 0)").Scan(&highest).Error; err != nil {
		return 1
	}
	return highest + 1
}

// EditIssue rewrites the writable fields of an issue, but only when the
// stored row still carries expectedVersion; the version it writes is
// expectedVersion+1. A nil pointer keeps the field as it is, an empty
// string clears it. Only the status is guarded by the move table — a
// settled requirement may still gain a clearer wording.
func (r *IssuesRepo) EditIssue(id string, expectedVersion int64,
	title, description, assignee *string) (domain.Issue, error) {
	updates := map[string]any{}
	if title != nil {
		cleaned := strings.TrimSpace(*title)
		if cleaned == "" {
			return domain.Issue{}, errors.New("issue title is required")
		}
		updates["title"] = cleaned
	}
	if description != nil {
		updates["description"] = *description
	}
	if assignee != nil {
		updates["assignee"] = strings.TrimSpace(*assignee)
	}
	if len(updates) == 0 {
		issue, _ := r.Issue(id)
		return issue, nil
	}
	updates["version"] = expectedVersion + 1
	updates["updated_at"] = timePtr(time.Now().UTC())
	if err := r.casIssue(id, expectedVersion, updates); err != nil {
		return domain.Issue{}, err
	}
	issue, _ := r.Issue(id)
	return issue, nil
}

// TransitionIssue moves an issue from one status to another, but only when
// the stored row still carries the status and the version the caller saw,
// and only along a move the ruling allows. The timeline line lands in the
// same transaction, so an event never survives the move it records.
func (r *IssuesRepo) TransitionIssue(id, from, to string, expectedVersion int64, actor string) (domain.Issue, error) {
	id = strings.TrimSpace(id)
	if !domain.LegalIssueMove(from, to) {
		return domain.Issue{}, fmt.Errorf("an %s issue cannot move to %s", from, to)
	}
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&issueRow{}).
			Where("id = ? AND status = ? AND version = ?", id, from, expectedVersion).
			Updates(map[string]any{
				"status": to, "version": expectedVersion + 1,
				"updated_at": timePtr(time.Now().UTC()),
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrIssueConflict
		}
		return appendIssueEvent(tx, id, "status", actor, from+" → "+to)
	})
	if err != nil {
		return domain.Issue{}, err
	}
	issue, _ := r.Issue(id)
	return issue, nil
}

// casIssue rewrites an issue row only when it still carries expectedVersion.
func (r *IssuesRepo) casIssue(id string, expectedVersion int64, updates map[string]any) error {
	res := r.DB.Model(&issueRow{}).
		Where("id = ? AND version = ?", strings.TrimSpace(id), expectedVersion).
		Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrIssueConflict
	}
	return nil
}

// AddIssueComment appends one message to the discussion thread of an issue.
// It returns the stored comment, with the id and the timestamp the store
// gave it.
func (r *IssuesRepo) AddIssueComment(c domain.IssueComment) (domain.IssueComment, error) {
	c.IssueID = strings.TrimSpace(c.IssueID)
	c.Author = strings.TrimSpace(c.Author)
	if c.IssueID == "" || c.Author == "" || strings.TrimSpace(c.Body) == "" {
		return domain.IssueComment{}, errors.New("comment needs an issue, an author and a body")
	}
	if c.AuthorKind == "" {
		c.AuthorKind = domain.CommentAuthorAgent
	}
	if c.ID == "" {
		c.ID = newCollabID("icomment")
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = time.Now().UTC()
	}
	row := issueCommentRow{
		ID: c.ID, IssueID: c.IssueID, Author: c.Author, AuthorKind: c.AuthorKind,
		Body: c.Body, Created: timePtr(c.CreatedAt),
	}
	if err := r.DB.Create(&row).Error; err != nil {
		return domain.IssueComment{}, err
	}
	return c, nil
}

// IssueComments returns the discussion thread of an issue, oldest first.
func (r *IssuesRepo) IssueComments(issueID string) []domain.IssueComment {
	var rows []issueCommentRow
	if err := r.DB.Where("issue_id = ?", strings.TrimSpace(issueID)).
		Order("created_at ASC, id ASC").Find(&rows).Error; err != nil {
		return []domain.IssueComment{}
	}
	out := make([]domain.IssueComment, 0, len(rows))
	for _, row := range rows {
		comment := domain.IssueComment{
			ID: row.ID, IssueID: row.IssueID, Author: row.Author,
			AuthorKind: row.AuthorKind, Body: row.Body,
		}
		if row.Created != nil {
			comment.CreatedAt = *row.Created
		}
		out = append(out, comment)
	}
	return out
}

// IssueEvents returns the timeline of an issue, oldest first.
func (r *IssuesRepo) IssueEvents(issueID string) []domain.IssueEvent {
	var rows []issueEventRow
	if err := r.DB.Where("issue_id = ?", strings.TrimSpace(issueID)).
		Order("created_at ASC, id ASC").Find(&rows).Error; err != nil {
		return []domain.IssueEvent{}
	}
	out := make([]domain.IssueEvent, 0, len(rows))
	for _, row := range rows {
		event := domain.IssueEvent{
			ID: row.ID, IssueID: row.IssueID, Type: row.Type,
			Actor: row.Actor, Detail: row.Detail,
		}
		if row.Created != nil {
			event.CreatedAt = *row.Created
		}
		out = append(out, event)
	}
	return out
}

// preserveIssueCreatedAt keeps the moment an issue was created, even when
// the writer does not know it.
func (r *IssuesRepo) preserveIssueCreatedAt(id string, fallback time.Time) *time.Time {
	var row issueRow
	if err := r.DB.Select("created_at").Where("id = ?", id).Take(&row).Error; err == nil && row.Created != nil {
		return row.Created
	}
	return timePtr(fallback)
}

// issueFromRow maps an issues row onto the domain entity.
func issueFromRow(row issueRow) domain.Issue {
	issue := domain.Issue{
		ID: row.ID, ProjectID: row.ProjectID, Number: row.Number,
		Title: row.Title, Description: row.Description,
		Status: row.Status, Assignee: row.Assignee, Version: row.Version,
	}
	if row.Created != nil {
		issue.CreatedAt = *row.Created
	}
	if row.Updated != nil {
		issue.UpdatedAt = *row.Updated
	}
	return issue
}

// appendIssueEvent writes one line of the timeline inside the caller's
// transaction, so an event never survives the move it records.
func appendIssueEvent(tx *gorm.DB, issueID, eventType, actor, detail string) error {
	row := issueEventRow{
		ID: newCollabID("event"), IssueID: issueID, Type: eventType,
		Actor: actor, Detail: detail, Created: timePtr(time.Now().UTC()),
	}
	return tx.Create(&row).Error
}
