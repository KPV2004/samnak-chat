// Package postgres implements the task Repository with sqlc queries.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/adapter/postgres/gen"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/domain"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/usecase"
	"github.com/KPV2004/samnak-chat/apps/server/internal/platform/database"
)

// Repo implements usecase.Repository. It runs on the transaction in the
// context when there is one, otherwise on the pool.
type Repo struct {
	pool *pgxpool.Pool
}

var _ usecase.Repository = (*Repo)(nil)

// New returns a Repo. pool may be nil when the process builds the OpenAPI
// document without a database; every call then fails with an error.
func New(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

func (r *Repo) q(ctx context.Context) (*gen.Queries, error) {
	if r.pool == nil {
		return nil, errors.New("task: database is not configured")
	}
	return gen.New(database.Querier(ctx, r.pool)), nil
}

// id parses an ID. Text that is not a UUID cannot match any row, so it is
// reported as not found instead of reaching the database.
func id(s string) (uuid.UUID, error) {
	u, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%q: %w", s, app.ErrNotFound)
	}
	return u, nil
}

// optID parses an ID that may be empty, which is NULL.
func optID(s string) (*uuid.UUID, error) {
	if s == "" {
		return nil, nil
	}
	u, err := id(s)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func str(u *uuid.UUID) string {
	if u == nil {
		return ""
	}
	return u.String()
}

func posPtr(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int32)
	return &n
}

func posInt(v *int) pgtype.Int4 {
	if v == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*v), Valid: true}
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func wrap(err error, what string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%s: %w", what, app.ErrNotFound)
	}
	return fmt.Errorf("task: %s: %w", what, err)
}

func toDomain(row gen.TaskItem) domain.Task {
	return domain.Task{
		ID: row.ID.String(), WorkspaceID: row.WorkspaceID.String(), ChannelID: row.ChannelID.String(),
		SourceMessageID: str(row.SourceMessageID), MessageID: str(row.MessageID),
		Title: row.Title, Description: row.Description, CreatorID: row.CreatorID.String(), AssigneeID: str(row.AssigneeID),
		DueAt: utc(row.DueAt), Priority: domain.Priority(row.Priority), Status: domain.Status(row.Status),
		ProjectID: str(row.ProjectID), ProjectColumnID: str(row.ProjectColumnID), ProjectPosition: posPtr(row.ProjectPosition),
		DueSoonSentAt: utc(row.DueSoonSentAt), OverdueSentAt: utc(row.OverdueSentAt),
		CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC(),
	}
}

func (r *Repo) Insert(ctx context.Context, t domain.Task) (domain.Task, error) {
	q, err := r.q(ctx)
	if err != nil {
		return domain.Task{}, err
	}
	p := gen.InsertTaskParams{
		Title: t.Title, Description: t.Description, DueAt: utc(t.DueAt),
		Priority: string(t.Priority), Status: string(t.Status), CreatedAt: t.CreatedAt.UTC(), UpdatedAt: t.UpdatedAt.UTC(),
	}
	for _, f := range []struct {
		dst *uuid.UUID
		src string
	}{{&p.ID, t.ID}, {&p.WorkspaceID, t.WorkspaceID}, {&p.ChannelID, t.ChannelID}, {&p.CreatorID, t.CreatorID}} {
		if *f.dst, err = id(f.src); err != nil {
			return domain.Task{}, err
		}
	}
	if p.SourceMessageID, err = optID(t.SourceMessageID); err != nil {
		return domain.Task{}, err
	}
	if p.AssigneeID, err = optID(t.AssigneeID); err != nil {
		return domain.Task{}, err
	}
	if p.ProjectID, err = optID(t.ProjectID); err != nil {
		return domain.Task{}, err
	}
	if p.ProjectColumnID, err = optID(t.ProjectColumnID); err != nil {
		return domain.Task{}, err
	}
	p.ProjectPosition = posInt(t.ProjectPosition)
	row, err := q.InsertTask(ctx, p)
	if err != nil {
		return domain.Task{}, wrap(err, "insert task")
	}
	return toDomain(row), nil
}

func (r *Repo) get(ctx context.Context, workspaceID, taskID string, lock bool) (domain.Task, error) {
	q, err := r.q(ctx)
	if err != nil {
		return domain.Task{}, err
	}
	wid, err := id(workspaceID)
	if err != nil {
		return domain.Task{}, err
	}
	tid, err := id(taskID)
	if err != nil {
		return domain.Task{}, err
	}
	var row gen.TaskItem
	if lock {
		row, err = q.GetTaskForUpdate(ctx, gen.GetTaskForUpdateParams{ID: tid, WorkspaceID: wid})
	} else {
		row, err = q.GetTask(ctx, gen.GetTaskParams{ID: tid, WorkspaceID: wid})
	}
	if err != nil {
		return domain.Task{}, wrap(err, "get task")
	}
	return toDomain(row), nil
}

func (r *Repo) Get(ctx context.Context, workspaceID, taskID string) (domain.Task, error) {
	return r.get(ctx, workspaceID, taskID, false)
}

func (r *Repo) GetForUpdate(ctx context.Context, workspaceID, taskID string) (domain.Task, error) {
	return r.get(ctx, workspaceID, taskID, true)
}

func (r *Repo) Update(ctx context.Context, t domain.Task) (domain.Task, error) {
	q, err := r.q(ctx)
	if err != nil {
		return domain.Task{}, err
	}
	p := gen.UpdateTaskParams{
		Title: t.Title, Description: t.Description, DueAt: utc(t.DueAt), Priority: string(t.Priority), Status: string(t.Status),
		DueSoonSentAt: utc(t.DueSoonSentAt), OverdueSentAt: utc(t.OverdueSentAt), UpdatedAt: t.UpdatedAt.UTC(),
	}
	if p.ID, err = id(t.ID); err != nil {
		return domain.Task{}, err
	}
	if p.WorkspaceID, err = id(t.WorkspaceID); err != nil {
		return domain.Task{}, err
	}
	if p.AssigneeID, err = optID(t.AssigneeID); err != nil {
		return domain.Task{}, err
	}
	if p.ProjectID, err = optID(t.ProjectID); err != nil {
		return domain.Task{}, err
	}
	if p.ProjectColumnID, err = optID(t.ProjectColumnID); err != nil {
		return domain.Task{}, err
	}
	p.ProjectPosition = posInt(t.ProjectPosition)
	row, err := q.UpdateTask(ctx, p)
	if err != nil {
		return domain.Task{}, wrap(err, "update task")
	}
	return toDomain(row), nil
}

func (r *Repo) SetMessage(ctx context.Context, workspaceID, taskID, messageID string) (bool, error) {
	q, err := r.q(ctx)
	if err != nil {
		return false, err
	}
	p := gen.SetTaskMessageParams{}
	if p.WorkspaceID, err = id(workspaceID); err != nil {
		return false, err
	}
	if p.ID, err = id(taskID); err != nil {
		return false, err
	}
	mid, err := id(messageID)
	if err != nil {
		return false, err
	}
	p.MessageID = &mid
	n, err := q.SetTaskMessage(ctx, p)
	if err != nil {
		return false, wrap(err, "set task message")
	}
	return n == 1, nil
}

func (r *Repo) List(ctx context.Context, workspaceID string, f usecase.Filter, afterID string, limit int) ([]domain.Task, error) {
	q, err := r.q(ctx)
	if err != nil {
		return nil, err
	}
	p := gen.ListTasksParams{
		Statuses: make([]string, len(f.Statuses)), DueFrom: utc(f.DueFrom), DueBefore: utc(f.DueBefore),
		OpenOnly: f.OpenOnly, PageSize: int32(limit), ByPosition: f.ProjectID != "" || f.ColumnID != "",
		AfterPosition: posInt(f.AfterPosition),
	}
	for i, s := range f.Statuses {
		p.Statuses[i] = string(s)
	}
	if p.WorkspaceID, err = id(workspaceID); err != nil {
		return nil, err
	}
	for _, o := range []struct {
		dst **uuid.UUID
		src string
	}{{&p.AssigneeID, f.AssigneeID}, {&p.CreatorID, f.CreatorID}, {&p.ChannelID, f.ChannelID}, {&p.ProjectID, f.ProjectID}, {&p.ProjectColumnID, f.ColumnID}, {&p.AfterID, afterID}} {
		if *o.dst, err = optID(o.src); err != nil {
			return nil, err
		}
	}
	rows, err := q.ListTasks(ctx, p)
	if err != nil {
		return nil, wrap(err, "list tasks")
	}
	out := make([]domain.Task, len(rows))
	for i, row := range rows {
		out[i] = toDomain(row)
	}
	return out, nil
}

func due(rows []gen.ClaimDueSoonRow) []usecase.Due {
	out := make([]usecase.Due, 0, len(rows))
	for _, r := range rows {
		if r.DueAt == nil {
			continue // the query only returns rows with a due date
		}
		out = append(out, usecase.Due{TaskID: r.ID.String(), WorkspaceID: r.WorkspaceID.String(), AssigneeID: str(r.AssigneeID), DueAt: r.DueAt.UTC()})
	}
	return out
}

func (r *Repo) ClaimDueSoon(ctx context.Context, now, horizon time.Time, batch int) ([]usecase.Due, error) {
	q, err := r.q(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := q.ClaimDueSoon(ctx, gen.ClaimDueSoonParams{Now: now.UTC(), Horizon: horizon.UTC(), Batch: int32(batch)})
	if err != nil {
		return nil, wrap(err, "claim due soon")
	}
	return due(rows), nil
}

func (r *Repo) ClaimOverdue(ctx context.Context, now time.Time, batch int) ([]usecase.Due, error) {
	q, err := r.q(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := q.ClaimOverdue(ctx, gen.ClaimOverdueParams{Now: now.UTC(), Batch: int32(batch)})
	if err != nil {
		return nil, wrap(err, "claim overdue")
	}
	out := make([]gen.ClaimDueSoonRow, len(rows))
	for i, row := range rows {
		out[i] = gen.ClaimDueSoonRow(row)
	}
	return due(out), nil
}

// ListCardsInColumn returns one column's cards in position order.
func (r *Repo) ListCardsInColumn(ctx context.Context, workspaceID, projectID, columnID string) ([]domain.Task, error) {
	q, err := r.q(ctx)
	if err != nil {
		return nil, err
	}
	wid, err := id(workspaceID)
	if err != nil {
		return nil, err
	}
	pid, err := id(projectID)
	if err != nil {
		return nil, err
	}
	col, err := id(columnID)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListCardsInColumn(ctx, gen.ListCardsInColumnParams{WorkspaceID: wid, ProjectID: &pid, ColumnID: &col})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Task, len(rows))
	for i, row := range rows {
		out[i] = toDomain(row)
	}
	return out, nil
}

// UpdateCard writes only the card placement of one task.
func (r *Repo) UpdateCard(ctx context.Context, workspaceID, taskID, columnID string, position *int, status domain.Status, now time.Time) error {
	q, err := r.q(ctx)
	if err != nil {
		return err
	}
	wid, err := id(workspaceID)
	if err != nil {
		return err
	}
	tid, err := id(taskID)
	if err != nil {
		return err
	}
	col, err := optID(columnID)
	if err != nil {
		return err
	}
	return wrap(q.UpdateTaskCard(ctx, gen.UpdateTaskCardParams{
		ProjectColumnID: col, ProjectPosition: posInt(position), Status: string(status), UpdatedAt: now.UTC(), ID: tid, WorkspaceID: wid,
	}), "move card")
}

// ListProjectIDsForUser returns the boards whose cards the user created or is
// assigned, for the guest visibility rule.
func (r *Repo) ListProjectIDsForUser(ctx context.Context, workspaceID, userID string) ([]string, error) {
	q, err := r.q(ctx)
	if err != nil {
		return nil, err
	}
	wid, err := id(workspaceID)
	if err != nil {
		return nil, err
	}
	uid, err := id(userID)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListProjectIDsForUser(ctx, gen.ListProjectIDsForUserParams{WorkspaceID: wid, UserID: uid})
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if row != nil {
			out = append(out, row.String())
		}
	}
	return out, nil
}

// ListProjectCardRefs returns the board and channel of every card on the given
// boards.
func (r *Repo) ListProjectCardRefs(ctx context.Context, workspaceID string, projectIDs []string) ([]usecase.ProjectCardRef, error) {
	q, err := r.q(ctx)
	if err != nil {
		return nil, err
	}
	wid, err := id(workspaceID)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(projectIDs))
	for _, raw := range projectIDs {
		pid, err := id(raw)
		if err != nil {
			return nil, err
		}
		ids = append(ids, pid)
	}
	rows, err := q.ListProjectCardRefs(ctx, gen.ListProjectCardRefsParams{WorkspaceID: wid, ProjectIds: ids})
	if err != nil {
		return nil, err
	}
	out := make([]usecase.ProjectCardRef, len(rows))
	for i, row := range rows {
		out[i] = usecase.ProjectCardRef{ProjectID: str(row.ProjectID), ChannelID: row.ChannelID.String()}
	}
	return out, nil
}

func attachmentOf(row gen.TaskAttachment) domain.Attachment {
	return domain.Attachment{
		ID: row.ID.String(), TaskID: str(row.TaskID), WorkspaceID: row.WorkspaceID.String(), UploaderID: row.UploaderID.String(),
		ObjectKey: row.ObjectKey, FileName: row.FileName, Size: row.Size, MimeType: row.MimeType, CreatedAt: row.CreatedAt.UTC(),
	}
}

// InsertAttachment records an uploaded file.
func (r *Repo) InsertAttachment(ctx context.Context, a domain.Attachment) (domain.Attachment, error) {
	q, err := r.q(ctx)
	if err != nil {
		return domain.Attachment{}, err
	}
	aid, err := id(a.ID)
	if err != nil {
		return domain.Attachment{}, err
	}
	wid, err := id(a.WorkspaceID)
	if err != nil {
		return domain.Attachment{}, err
	}
	uid, err := id(a.UploaderID)
	if err != nil {
		return domain.Attachment{}, err
	}
	row, err := q.InsertTaskAttachment(ctx, gen.InsertTaskAttachmentParams{
		ID: aid, WorkspaceID: wid, UploaderID: uid, ObjectKey: a.ObjectKey, FileName: a.FileName,
		Size: a.Size, MimeType: a.MimeType, CreatedAt: a.CreatedAt,
	})
	return attachmentOf(row), wrap(err, "attachment")
}

// Attachment returns one file of the workspace.
func (r *Repo) Attachment(ctx context.Context, workspaceID, attachmentID string) (domain.Attachment, error) {
	q, err := r.q(ctx)
	if err != nil {
		return domain.Attachment{}, err
	}
	wid, err := id(workspaceID)
	if err != nil {
		return domain.Attachment{}, err
	}
	aid, err := id(attachmentID)
	if err != nil {
		return domain.Attachment{}, err
	}
	row, err := q.GetTaskAttachment(ctx, gen.GetTaskAttachmentParams{ID: aid, WorkspaceID: wid})
	return attachmentOf(row), wrap(err, "attachment")
}

// AttachmentsByIDs returns the files of the workspace among ids.
func (r *Repo) AttachmentsByIDs(ctx context.Context, workspaceID string, ids []string) ([]domain.Attachment, error) {
	q, err := r.q(ctx)
	if err != nil {
		return nil, err
	}
	wid, err := id(workspaceID)
	if err != nil {
		return nil, err
	}
	parsed := make([]uuid.UUID, 0, len(ids))
	for _, raw := range ids {
		aid, err := id(raw)
		if err != nil {
			return nil, err
		}
		parsed = append(parsed, aid)
	}
	rows, err := q.ListTaskAttachmentsByIDs(ctx, gen.ListTaskAttachmentsByIDsParams{WorkspaceID: wid, Ids: parsed})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Attachment, len(rows))
	for i, row := range rows {
		out[i] = attachmentOf(row)
	}
	return out, nil
}

// AttachmentsOf returns a task's files.
func (r *Repo) AttachmentsOf(ctx context.Context, taskID string) ([]domain.Attachment, error) {
	q, err := r.q(ctx)
	if err != nil {
		return nil, err
	}
	tid, err := id(taskID)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListTaskAttachments(ctx, &tid)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Attachment, len(rows))
	for i, row := range rows {
		out[i] = attachmentOf(row)
	}
	return out, nil
}

// ReplaceTaskAttachments makes ids the task's exact set of files.
func (r *Repo) ReplaceTaskAttachments(ctx context.Context, workspaceID, taskID string, ids []string) error {
	q, err := r.q(ctx)
	if err != nil {
		return err
	}
	wid, err := id(workspaceID)
	if err != nil {
		return err
	}
	tid, err := id(taskID)
	if err != nil {
		return err
	}
	if err := q.ClearTaskAttachments(ctx, &tid); err != nil {
		return err
	}
	for _, raw := range ids {
		aid, err := id(raw)
		if err != nil {
			return err
		}
		if err := q.SetTaskAttachment(ctx, gen.SetTaskAttachmentParams{TaskID: &tid, ID: aid, WorkspaceID: wid}); err != nil {
			return err
		}
	}
	return nil
}

// NextCardPosition returns the position that appends a card to a column.
func (r *Repo) NextCardPosition(ctx context.Context, columnID string) (int, error) {
	q, err := r.q(ctx)
	if err != nil {
		return 0, err
	}
	cid, err := id(columnID)
	if err != nil {
		return 0, err
	}
	n, err := q.NextCardPosition(ctx, &cid)
	return int(n), err
}

// LockCardColumn serializes appends within a transaction, so two cards that
// read the same max position cannot take one place.
func (r *Repo) LockCardColumn(ctx context.Context, columnID string) error {
	q, err := r.q(ctx)
	if err != nil {
		return err
	}
	cid, err := id(columnID)
	if err != nil {
		return err
	}
	return q.LockCardColumn(ctx, cid.String())
}
