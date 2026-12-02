package handler

import (
	"fmt"
	"net/http"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

type CommentHandler struct {
	session SessionFunc
	svc     *service.CommentService
}

func NewCommentHandler(session SessionFunc, svc *service.CommentService) *CommentHandler {
	return &CommentHandler{session: session, svc: svc}
}

func (h *CommentHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/w/{ws}/comments/recent", h.recent)
	mux.HandleFunc("GET /api/w/{ws}/tasks/{id}/comments", h.list)
	mux.HandleFunc("POST /api/w/{ws}/tasks/{id}/comments", h.create)
	mux.HandleFunc("PATCH /api/w/{ws}/comments/{id}", h.update)
	mux.HandleFunc("DELETE /api/w/{ws}/comments/{id}", h.delete)
}

type commentResponse struct {
	ID         string `json:"id"`
	TaskID     string `json:"task_id"`
	AuthorID   string `json:"author_id"`
	AuthorName string `json:"author_name"`
	Body       string `json:"body"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
	// IsOwn tells the client whether the current member may edit or delete it.
	IsOwn bool `json:"is_own"`
}

type commentRequest struct {
	Body string `json:"body"`
}

func (h *CommentHandler) toResponse(c model.Comment, membershipID string) commentResponse {
	return commentResponse{
		ID:         c.ID,
		TaskID:     c.TaskID,
		AuthorID:   c.AuthorID,
		AuthorName: c.AuthorName,
		Body:       c.Body,
		CreatedAt:  c.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:  c.UpdatedAt.UTC().Format(time.RFC3339),
		IsOwn:      c.AuthorID == membershipID,
	}
}

type recentCommentResponse struct {
	ID         string `json:"id"`
	TaskID     string `json:"task_id"`
	TaskTitle  string `json:"task_title"`
	ProjectID  string `json:"project_id"`
	PlanID     string `json:"plan_id"`
	ParentID   string `json:"parent_id"`
	AuthorName string `json:"author_name"`
	Body       string `json:"body"`
	CreatedAt  string `json:"created_at"`
}

// recent lists comments by other members since the `since` query parameter
// (RFC 3339, required).
func (h *CommentHandler) recent(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	since, err := time.Parse(time.RFC3339, r.URL.Query().Get("since"))
	if err != nil {
		writeError(w, r, fmt.Errorf("%w: since", service.ErrInvalidInput))
		return
	}
	comments, err := h.svc.Recent(r.Context(), sess, since)
	if err != nil {
		writeError(w, r, err)
		return
	}
	res := make([]recentCommentResponse, 0, len(comments))
	for _, c := range comments {
		res = append(res, recentCommentResponse{
			ID:         c.ID,
			TaskID:     c.TaskID,
			TaskTitle:  c.TaskTitle,
			ProjectID:  c.ProjectID,
			PlanID:     c.PlanID,
			ParentID:   c.ParentID,
			AuthorName: c.AuthorName,
			Body:       c.Body,
			CreatedAt:  c.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *CommentHandler) list(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	comments, err := h.svc.List(r.Context(), sess, r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	res := make([]commentResponse, 0, len(comments))
	for _, c := range comments {
		res = append(res, h.toResponse(c, sess.MembershipID))
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *CommentHandler) create(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req commentRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	comment, err := h.svc.Create(r.Context(), sess, r.PathValue("id"), req.Body)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, h.toResponse(comment, sess.MembershipID))
}

func (h *CommentHandler) update(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req commentRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	comment, err := h.svc.Update(r.Context(), sess, r.PathValue("id"), req.Body)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, h.toResponse(comment, sess.MembershipID))
}

func (h *CommentHandler) delete(w http.ResponseWriter, r *http.Request) {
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
