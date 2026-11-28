package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"vocabbackend/internal/repository"
)

// All NoteHandler methods must be wrapped by RequireAuth, which provides the user ID.
type NoteHandler struct {
	logger   *slog.Logger
	noteRepo repository.NoteRepository
}

func NewNoteHandler(logger *slog.Logger, noteRepo repository.NoteRepository) *NoteHandler {
	return &NoteHandler{
		logger:   logger,
		noteRepo: noteRepo,
	}
}

type createNoteRequest struct {
	Text string `json:"text"`
}

func (h *NoteHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r.Context())

	var req createNoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.logger.Warn("note create: invalid body", "err", err)
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Text) == "" {
		http.Error(w, "Text is required", http.StatusBadRequest)
		return
	}

	note, err := h.noteRepo.Create(r.Context(), userID, req.Text)
	if err != nil {
		h.logger.Error("note create", "err", err, "user_id", userID)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, h.logger, http.StatusCreated, note)
}

func (h *NoteHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r.Context())

	notes, err := h.noteRepo.List(r.Context(), userID)
	if err != nil {
		h.logger.Error("note list", "err", err, "user_id", userID)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, notes)
}

func (h *NoteHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r.Context())
	id := r.PathValue("id") // from the {id} in the route pattern

	note, err := h.noteRepo.Get(r.Context(), userID, id)
	// Someone else's note also gives 404, so users can't probe which IDs exist.
	if errors.Is(err, repository.ErrNotFound) {
		http.Error(w, "Note not found", http.StatusNotFound)
		return
	}
	if err != nil {
		h.logger.Error("note get", "err", err, "user_id", userID, "note_id", id)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, note)
}

func (h *NoteHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r.Context())
	id := r.PathValue("id")

	err := h.noteRepo.Delete(r.Context(), userID, id)
	if errors.Is(err, repository.ErrNotFound) {
		http.Error(w, "Note not found", http.StatusNotFound)
		return
	}
	if err != nil {
		h.logger.Error("note delete", "err", err, "user_id", userID, "note_id", id)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// writeJSON sends v as JSON with the given status code.
func writeJSON(w http.ResponseWriter, logger *slog.Logger, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		logger.Error("encode response", "err", err)
	}
}
