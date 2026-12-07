package repo

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"looplite/internal/domain"

	"gorm.io/gorm"
)

// collabSeq disambiguates ids minted inside the same clock tick.
var collabSeq atomic.Int64

// newCollabID mints an id for a comment or an event. The nanosecond clock
// keeps ids roughly time-ordered, the counter keeps them unique.
func newCollabID(prefix string) string {
	return fmt.Sprintf("%s-%013d-%06d", prefix, time.Now().UTC().UnixNano(), collabSeq.Add(1))
}

// mentionPattern matches an @<login> token inside a comment body. The
// token charset mirrors the logins this platform mints and accepts
// (letters, digits, dot, underscore, hyphen); resolution is an exact
// match against existing logins afterwards (A-MENTIONS ①).
var mentionPattern = regexp.MustCompile(`@([A-Za-z0-9_.-]+)`)

// parseMentions returns the distinct @logins a comment calls out, in
// order of first appearance. It never errors: a body without mentions
// yields an empty slice, and the same login twice yields one entry.
func parseMentions(body string) []string {
	matches := mentionPattern.FindAllStringSubmatch(body, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(matches))
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		login := match[1]
		if seen[login] {
			continue
		}
		seen[login] = true
		out = append(out, login)
	}
	return out
}

// mentionNotifications resolves the parsed logins into inbox rows. Only
// logins that exist get a notification (the card ruling: an unknown login
// is ignored, not an error) and the author never notifies themselves.
// Rows are minted here, so ids and timestamps share the comment's clock.
func (r *WorkOrdersRepo) mentionNotifications(c domain.WorkOrderComment) []domain.Notification {
	logins := parseMentions(c.Body)
	if len(logins) == 0 {
		return nil
	}
	now := time.Now().UTC()
	out := make([]domain.Notification, 0, len(logins))
	for _, login := range logins {
		if login == c.Author {
			continue
		}
		if _, found := r.users.UserByLoginName(login); !found {
			continue
		}
		out = append(out, domain.Notification{
			ID:          newCollabID("notif"),
			Recipient:   login,
			WorkOrderID: c.WorkOrderID,
			CommentID:   c.ID,
			CreatedAt:   now,
		})
	}
	return out
}

// AddWorkOrderComment appends one message to the discussion thread of a work
// order. It returns the stored comment, with the id and the timestamp the
// store gave it. The write parses @mentions once (A-MENTIONS): the stored
// comment records every login the body calls out, and one notification per
// existing recipient lands in the inbox in the same transaction — a
// comment and its notifications are never split.
func (r *WorkOrdersRepo) AddWorkOrderComment(c domain.WorkOrderComment) (domain.WorkOrderComment, error) {
	c.WorkOrderID = strings.TrimSpace(c.WorkOrderID)
	c.Author = strings.TrimSpace(c.Author)
	if c.WorkOrderID == "" || c.Author == "" || strings.TrimSpace(c.Body) == "" {
		return domain.WorkOrderComment{}, errors.New("comment needs a work order, an author and a body")
	}
	if c.AuthorKind == "" {
		c.AuthorKind = domain.CommentAuthorAgent
	}
	if c.ID == "" {
		c.ID = newCollabID("comment")
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = time.Now().UTC()
	}
	c.Mentions = parseMentions(c.Body)
	notifications := r.mentionNotifications(c)
	row := workOrderCommentRow{
		ID: c.ID, WorkOrderID: c.WorkOrderID, Author: c.Author, AuthorKind: c.AuthorKind,
		Body: c.Body, Mentions: string(jsonBytes(c.Mentions)), Created: timePtr(c.CreatedAt),
	}
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		if len(notifications) == 0 {
			return nil
		}
		return tx.Create(&notifications).Error
	})
	if err != nil {
		return domain.WorkOrderComment{}, err
	}
	return c, nil
}

// WorkOrderComments returns the discussion thread of a work order, oldest
// first.
func (r *WorkOrdersRepo) WorkOrderComments(workOrderID string) []domain.WorkOrderComment {
	var rows []workOrderCommentRow
	if err := r.DB.Where("work_order_id = ?", workOrderID).
		Order("created_at ASC, id ASC").Find(&rows).Error; err != nil {
		return []domain.WorkOrderComment{}
	}
	out := make([]domain.WorkOrderComment, 0, len(rows))
	for _, row := range rows {
		comment := domain.WorkOrderComment{
			ID: row.ID, WorkOrderID: row.WorkOrderID, Author: row.Author,
			AuthorKind: row.AuthorKind, Body: row.Body,
		}
		if row.Created != nil {
			comment.CreatedAt = *row.Created
		}
		_ = jsonUnmarshal([]byte(row.Mentions), &comment.Mentions)
		out = append(out, comment)
	}
	return out
}

// WorkOrderEvents returns the timeline of a work order, oldest first.
func (r *WorkOrdersRepo) WorkOrderEvents(workOrderID string) []domain.WorkOrderEvent {
	var rows []workOrderEventRow
	if err := r.DB.Where("work_order_id = ?", workOrderID).
		Order("created_at ASC, id ASC").Find(&rows).Error; err != nil {
		return []domain.WorkOrderEvent{}
	}
	out := make([]domain.WorkOrderEvent, 0, len(rows))
	for _, row := range rows {
		event := domain.WorkOrderEvent{
			ID: row.ID, WorkOrderID: row.WorkOrderID, Type: row.Type,
			Actor: row.Actor, NodeID: row.NodeID, Detail: row.Detail,
		}
		if row.Created != nil {
			event.CreatedAt = *row.Created
		}
		out = append(out, event)
	}
	return out
}

// appendWorkOrderEvent writes one line of the timeline inside the caller's
// transaction, so an event never survives the write it records.
func appendWorkOrderEvent(tx *gorm.DB, workOrderID, eventType, actor, nodeID, detail string) error {
	row := workOrderEventRow{
		ID: newCollabID("event"), WorkOrderID: workOrderID, Type: eventType,
		Actor: actor, NodeID: nodeID, Detail: detail, Created: timePtr(time.Now().UTC()),
	}
	return tx.Create(&row).Error
}

// PutAcceptanceResults files the verdicts of one judge on the acceptance
// conditions of a work order. A filing is the judge's complete statement: it
// replaces every verdict the judge filed before, while the verdicts of the
// other side stay untouched.
func (r *WorkOrdersRepo) PutAcceptanceResults(workOrderID, judge string, results []domain.AcceptanceResult) error {
	workOrderID = strings.TrimSpace(workOrderID)
	judge = strings.TrimSpace(judge)
	if workOrderID == "" || judge == "" {
		return errors.New("acceptance results need a work order and a judge")
	}
	now := time.Now().UTC()
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("work_order_id = ? AND judge = ?", workOrderID, judge).
			Delete(&workOrderAcceptanceResultRow{}).Error; err != nil {
			return err
		}
		for _, result := range results {
			acceptanceID := strings.TrimSpace(result.AcceptanceID)
			if acceptanceID == "" {
				return errors.New("acceptance result needs an acceptance id")
			}
			if result.Verdict != domain.AcceptancePass && result.Verdict != domain.AcceptanceFail {
				return fmt.Errorf("acceptance %s: verdict must be pass or fail", acceptanceID)
			}
			judgedAt := result.JudgedAt
			if judgedAt.IsZero() {
				judgedAt = now
			}
			if err := upsert(tx, "work_order_acceptance_results", map[string]any{
				"work_order_id": workOrderID, "acceptance_id": acceptanceID, "judge": judge,
				"verdict": result.Verdict, "note": result.Note, "judged_at": timePtr(judgedAt),
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

// AcceptanceResults returns every verdict filed on the acceptance conditions
// of a work order, the agent's self-evaluation and the human's verdict side
// by side.
func (r *WorkOrdersRepo) AcceptanceResults(workOrderID string) []domain.AcceptanceResult {
	var rows []workOrderAcceptanceResultRow
	if err := r.DB.Where("work_order_id = ?", workOrderID).
		Order("acceptance_id ASC, judge ASC").Find(&rows).Error; err != nil {
		return []domain.AcceptanceResult{}
	}
	out := make([]domain.AcceptanceResult, 0, len(rows))
	for _, row := range rows {
		result := domain.AcceptanceResult{
			WorkOrderID: row.WorkOrderID, AcceptanceID: row.AcceptanceID,
			Judge: row.Judge, Verdict: row.Verdict, Note: row.Note,
		}
		if row.JudgedAt != nil {
			result.JudgedAt = *row.JudgedAt
		}
		out = append(out, result)
	}
	return out
}

// WorkOrderIDsMentioning returns the ids of the work orders whose discussion
// thread mentions the given account. The pull-based notification (D24) marks
// an order as mentioning me from this.
func (r *WorkOrdersRepo) WorkOrderIDsMentioning(account string) []string {
	account = strings.TrimSpace(account)
	if account == "" {
		return []string{}
	}
	// The mentions column is a JSON array of account names. SQLite walks it
	// with json_each; MySQL with JSON_TABLE.
	var query string
	if r.isMySQL() {
		query = `SELECT DISTINCT work_order_id FROM work_order_comments
			WHERE EXISTS (SELECT 1 FROM JSON_TABLE(mentions, '$[*]' COLUMNS (account TEXT PATH '$')) AS m
				WHERE m.account = ?)`
	} else {
		query = `SELECT DISTINCT work_order_id FROM work_order_comments
			WHERE EXISTS (SELECT 1 FROM json_each(work_order_comments.mentions)
				WHERE json_each.value = ?)`
	}
	var ids []string
	if err := r.DB.Raw(query, account).Scan(&ids).Error; err != nil {
		return []string{}
	}
	return ids
}

// WatchWorkOrder makes a watcher follow a work order. Following twice is a
// no-op, not an error.
func (r *WorkOrdersRepo) WatchWorkOrder(workOrderID, watcher string) error {
	workOrderID = strings.TrimSpace(workOrderID)
	watcher = strings.TrimSpace(watcher)
	if workOrderID == "" || watcher == "" {
		return errors.New("watching needs a work order and a watcher")
	}
	_, err := insertIgnore(r.DB, "work_order_watchers", map[string]any{
		"work_order_id": workOrderID, "watcher": watcher, "created_at": timePtr(time.Now().UTC()),
	})
	return err
}

// UnwatchWorkOrder stops a watcher from following a work order.
func (r *WorkOrdersRepo) UnwatchWorkOrder(workOrderID, watcher string) error {
	return r.DB.Where("work_order_id = ? AND watcher = ?", workOrderID, watcher).
		Delete(&workOrderWatcherRow{}).Error
}

// WorkOrderWatchers returns the watchers of a work order.
func (r *WorkOrdersRepo) WorkOrderWatchers(workOrderID string) []string {
	var rows []workOrderWatcherRow
	if err := r.DB.Where("work_order_id = ?", workOrderID).
		Order("created_at ASC, watcher ASC").Find(&rows).Error; err != nil {
		return []string{}
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.Watcher)
	}
	return out
}
