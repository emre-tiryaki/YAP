package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

type TaskHandler struct {
	session SessionFunc
	svc     *service.TaskService
}

func NewTaskHandler(session SessionFunc, svc *service.TaskService) *TaskHandler {
	return &TaskHandler{session: session, svc: svc}
}

func (h *TaskHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/w/{ws}/tasks/upcoming", h.upcoming)
	mux.HandleFunc("POST /api/w/{ws}/projects/{id}/tasks", h.create)
	mux.HandleFunc("GET /api/w/{ws}/projects/{id}/plans/{planId}/tasks", h.listByPlan)
	mux.HandleFunc("POST /api/w/{ws}/tasks/{id}/move", h.move)
	mux.HandleFunc("PATCH /api/w/{ws}/tasks/{id}", h.update)
	mux.HandleFunc("DELETE /api/w/{ws}/tasks/{id}", h.delete)
	mux.HandleFunc("GET /api/w/{ws}/tasks/{id}/subtasks", h.listSubtasks)
	mux.HandleFunc("POST /api/w/{ws}/tasks/{id}/subtasks", h.createSubtask)
	mux.HandleFunc("POST /api/w/{ws}/tasks/{id}/done", h.setDone)
	h.registerActivity(mux)
}

type taskResponse struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Description    string   `json:"description"`
	ProjectID      string   `json:"project_id"`
	ProjectName    string   `json:"project_name"`
	PlanID         string   `json:"plan_id"`
	StatusID       string   `json:"status_id"`
	Position       string   `json:"position"`
	DueDate        *string  `json:"due_date"`
	StartDate      *string  `json:"start_date"`
	Blocked        bool     `json:"blocked"`
	Priority       string   `json:"priority"`
	Number         int      `json:"number"`
	LabelIDs       []string `json:"label_ids"`
	StatusCategory string   `json:"status_category"`
	CompletedAt    *string  `json:"completed_at"`
	CreatedAt      string   `json:"created_at"`
	UpdatedAt      string   `json:"updated_at"`
}

type createTaskRequest struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	DueDate     *string `json:"due_date"`
	StartDate   *string `json:"start_date"`
	Priority    string  `json:"priority"`
	PlanID      string  `json:"plan_id"`
	StatusID    string  `json:"status_id"`
}

type planTaskResponse struct {
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	Description      string   `json:"description"`
	StatusID         string   `json:"status_id"`
	StatusCategory   string   `json:"status_category"`
	Position         string   `json:"position"`
	DueDate          *string  `json:"due_date"`
	StartDate        *string  `json:"start_date"`
	Blocked          bool     `json:"blocked"`
	Priority         string   `json:"priority"`
	Number           int      `json:"number"`
	LabelIDs         []string `json:"label_ids"`
	CompletedAt      *string  `json:"completed_at"`
	SubtaskCount     int      `json:"subtask_count"`
	DoneSubtaskCount int      `json:"done_subtask_count"`
	CommentCount     int      `json:"comment_count"`
	CreatedAt        string   `json:"created_at"`
	UpdatedAt        string   `json:"updated_at"`
}

type subtaskResponse struct {
	ID             string  `json:"id"`
	ParentID       string  `json:"parent_id"`
	Title          string  `json:"title"`
	PlanID         string  `json:"plan_id"`
	StatusID       string  `json:"status_id"`
	StatusCategory string  `json:"status_category"`
	CompletedAt    *string `json:"completed_at"`
}

type createSubtaskRequest struct {
	Title string `json:"title"`
}

type setDoneRequest struct {
	Done bool `json:"done"`
}

type moveTaskRequest struct {
	StatusID string `json:"status_id"`
	Index    int    `json:"index"`
}

// labelIDs makes a missing list an empty one, so the JSON is [] and not null.
func labelIDs(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

func formatTime(d *time.Time) *string {
	if d == nil {
		return nil
	}
	s := d.UTC().Format(time.RFC3339)
	return &s
}

func toTaskResponse(t model.Task) taskResponse {
	return taskResponse{
		ID:             t.ID,
		Title:          t.Title,
		Description:    t.Description,
		ProjectID:      t.ProjectID,
		ProjectName:    t.ProjectName,
		PlanID:         t.PlanID,
		StatusID:       t.StatusID,
		Position:       t.Position,
		StatusCategory: string(t.StatusCategory),
		DueDate:        formatTime(t.DueDate),
		StartDate:      formatTime(t.StartDate),
		Blocked:        t.Blocked,
		Priority:       string(t.Priority),
		Number:         t.Number,
		LabelIDs:       labelIDs(t.LabelIDs),
		CompletedAt:    formatTime(t.CompletedAt),
		CreatedAt:      t.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:      t.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func toPlanTaskResponse(t model.Task) planTaskResponse {
	return planTaskResponse{
		ID:               t.ID,
		Title:            t.Title,
		Description:      t.Description,
		StatusID:         t.StatusID,
		StatusCategory:   string(t.StatusCategory),
		Position:         t.Position,
		DueDate:          formatTime(t.DueDate),
		StartDate:        formatTime(t.StartDate),
		Blocked:          t.Blocked,
		Priority:         string(t.Priority),
		Number:           t.Number,
		LabelIDs:         labelIDs(t.LabelIDs),
		CompletedAt:      formatTime(t.CompletedAt),
		SubtaskCount:     t.SubtaskCount,
		DoneSubtaskCount: t.DoneSubtaskCount,
		CommentCount:     t.CommentCount,
		CreatedAt:        t.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:        t.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func toSubtaskResponse(t model.Task) subtaskResponse {
	return subtaskResponse{
		ID:             t.ID,
		ParentID:       t.ParentID,
		Title:          t.Title,
		PlanID:         t.PlanID,
		StatusID:       t.StatusID,
		StatusCategory: string(t.StatusCategory),
		CompletedAt:    formatTime(t.CompletedAt),
	}
}

func (h *TaskHandler) upcoming(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	tasks, err := h.svc.Upcoming(r.Context(), sess)
	if err != nil {
		writeError(w, r, err)
		return
	}
	res := make([]taskResponse, 0, len(tasks))
	for _, t := range tasks {
		res = append(res, toTaskResponse(t))
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *TaskHandler) create(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req createTaskRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}

	var raw string
	if req.DueDate != nil {
		raw = *req.DueDate
	}
	due, err := parseDueDate(raw)
	if err != nil {
		writeError(w, r, err)
		return
	}

	var rawStart string
	if req.StartDate != nil {
		rawStart = *req.StartDate
	}
	start, err := parseDueDate(rawStart)
	if err != nil {
		writeError(w, r, fmt.Errorf("%w: start_date", service.ErrInvalidInput))
		return
	}

	task, err := h.svc.Create(r.Context(), sess, r.PathValue("id"), service.CreateTaskInput{
		Title:       req.Title,
		Description: req.Description,
		DueDate:     due,
		StartDate:   start,
		Priority:    model.TaskPriority(req.Priority),
		PlanID:      req.PlanID,
		StatusID:    req.StatusID,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toTaskResponse(task))
}

func (h *TaskHandler) listByPlan(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	tasks, err := h.svc.ListByPlan(r.Context(), sess, r.PathValue("id"), r.PathValue("planId"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	res := make([]planTaskResponse, 0, len(tasks))
	for _, t := range tasks {
		res = append(res, toPlanTaskResponse(t))
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *TaskHandler) move(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req moveTaskRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	err = h.svc.Move(r.Context(), sess, r.PathValue("id"), service.MoveTaskInput{
		StatusID: req.StatusID,
		Index:    req.Index,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *TaskHandler) delete(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := h.svc.Delete(r.Context(), sess, r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// parseDueDate parses an RFC 3339 due date; an empty string means no date.
func parseDueDate(v string) (*time.Time, error) {
	if v == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return nil, fmt.Errorf("%w: due_date", service.ErrInvalidInput)
	}
	return &parsed, nil
}

// updateTaskRequest is a partial update: omitted (or null) title and
// description are kept. due_date is changed only when present; null or ""
// clears it. It stays raw so a present null can be told apart from absence.
type updateTaskRequest struct {
	Title       *string         `json:"title"`
	Description *string         `json:"description"`
	DueDate     json.RawMessage `json:"due_date"`
	StartDate   json.RawMessage `json:"start_date"`
	Priority    *string         `json:"priority"`
	LabelIDs    *[]string       `json:"label_ids"`
}

func (h *TaskHandler) update(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req updateTaskRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	in := service.UpdateTaskInput{Title: req.Title, Description: req.Description}
	if req.Priority != nil {
		priority := model.TaskPriority(*req.Priority)
		in.Priority = &priority
	}
	in.LabelIDs = req.LabelIDs
	if req.DueDate != nil {
		var raw *string
		if err := json.Unmarshal(req.DueDate, &raw); err != nil {
			writeError(w, r, fmt.Errorf("%w: due_date", service.ErrInvalidInput))
			return
		}
		var v string
		if raw != nil {
			v = *raw
		}
		due, err := parseDueDate(v)
		if err != nil {
			writeError(w, r, err)
			return
		}
		in.DueDate, in.DueDateSet = due, true
	}
	if req.StartDate != nil {
		var raw *string
		if err := json.Unmarshal(req.StartDate, &raw); err != nil {
			writeError(w, r, fmt.Errorf("%w: start_date", service.ErrInvalidInput))
			return
		}
		var v string
		if raw != nil {
			v = *raw
		}
		start, err := parseDueDate(v)
		if err != nil {
			writeError(w, r, fmt.Errorf("%w: start_date", service.ErrInvalidInput))
			return
		}
		in.StartDate, in.StartDateSet = start, true
	}

	task, err := h.svc.Update(r.Context(), sess, r.PathValue("id"), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toPlanTaskResponse(task))
}

func (h *TaskHandler) listSubtasks(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	tasks, err := h.svc.Subtasks(r.Context(), sess, r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	res := make([]subtaskResponse, 0, len(tasks))
	for _, t := range tasks {
		res = append(res, toSubtaskResponse(t))
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *TaskHandler) createSubtask(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req createSubtaskRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	task, err := h.svc.CreateSubtask(r.Context(), sess, r.PathValue("id"), req.Title)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toSubtaskResponse(task))
}

func (h *TaskHandler) setDone(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req setDoneRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	task, err := h.svc.SetDone(r.Context(), sess, r.PathValue("id"), req.Done)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSubtaskResponse(task))
}
