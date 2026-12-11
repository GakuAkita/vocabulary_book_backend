package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"vocabbackend/internal/model"
	"vocabbackend/internal/repository"
)

// NoteHandler handles note operations. All methods must be wrapped by RequireAuth,
// which provides the user ID.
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

// maxNotesPerRequest caps how many notes one create request may contain.
const maxNotesPerRequest = 100

// Create always takes a JSON array, even for one note: [{"id": "...", "text": "..."}].
// The client chooses each note's UUID. Either all notes are saved, or none.
func (h *NoteHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r.Context())

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MB
	var notes []model.Note
	if err := json.NewDecoder(r.Body).Decode(&notes); err != nil {
		h.logger.Warn("note create: invalid body", "err", err)
		http.Error(w, "Invalid request body: expected a JSON array of notes", http.StatusBadRequest)
		return
	}
	if len(notes) == 0 {
		http.Error(w, "At least one note is required", http.StatusBadRequest)
		return
	}
	if len(notes) > maxNotesPerRequest {
		http.Error(w, "Too many notes in one request", http.StatusRequestEntityTooLarge)
		return
	}

	seen := make(map[string]bool, len(notes))
	for _, n := range notes {
		if !validUUID(n.ID) {
			http.Error(w, "Invalid note id: "+n.ID, http.StatusBadRequest)
			return
		}
		if seen[n.ID] {
			http.Error(w, "Duplicate note id: "+n.ID, http.StatusBadRequest)
			return
		}
		seen[n.ID] = true
		if strings.TrimSpace(n.Text) == "" {
			http.Error(w, "Text is required for note "+n.ID, http.StatusBadRequest)
			return
		}
	}

	saved, err := h.noteRepo.Create(r.Context(), userID, notes)
	if errors.Is(err, repository.ErrNoteExists) {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if err != nil {
		h.logger.Error("note create", "err", err, "user_id", userID)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, h.logger, http.StatusCreated, saved)
	h.logger.Info("returned notes")
}

func (h *NoteHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r.Context())

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) //2^20 ~ 1M
	var notes []model.Note
	if err := json.NewDecoder(r.Body).Decode(&notes); err != nil {
		h.logger.Warn("note update:", "err", err)
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if len(notes) == 0 {
		http.Error(w, "At least one note is required", http.StatusBadRequest)
		return
	}
	if len(notes) > maxNotesPerRequest {
		http.Error(w, "Too many notes in one request", http.StatusRequestEntityTooLarge)
		return
	}

	seen := make(map[string]bool, len(notes))
	for _, n := range notes {
		if !validUUID(n.ID) {
			http.Error(w, "Invalid note id: "+n.ID, http.StatusBadRequest)
			return
		}
		if seen[n.ID] {
			http.Error(w, "Duplicate note id: "+n.ID, http.StatusBadRequest)
			return
		}
		seen[n.ID] = true
		if strings.TrimSpace(n.Text) == "" {
			http.Error(w, "Text is required for note "+n.ID, http.StatusBadRequest)
			return
		}
	}

	saved, err := h.noteRepo.Update(r.Context(), userID, notes)
	if errors.Is(err, repository.ErrNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		h.logger.Error("note update", "err", err, "user_id", userID)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, saved)
}

// Get returns the notes whose IDs are in the query string: ?id=a&id=b.
// Notes that don't exist or belong to someone else are simply left out,
// so users can't probe which IDs exist.
func (h *NoteHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r.Context())

	q := r.URL.Query()
	h.logger.Debug("note get", "query", q)
	ids := r.URL.Query()["id"]

	if len(ids) == 0 {
		http.Error(w, "At least one id is required", http.StatusBadRequest)
		return
	}
	if len(ids) > maxNotesPerRequest {
		http.Error(w, "Too many ids in one request", http.StatusBadRequest)
		return
	}
	for _, id := range ids {
		if !validUUID(id) {
			http.Error(w, "Invalid note id: "+id, http.StatusBadRequest)
			return
		}
	}

	notes, err := h.noteRepo.Get(r.Context(), userID, ids)
	if err != nil {
		h.logger.Error("note get", "err", err, "user_id", userID)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, notes)
}

// Query returns the user's notes filtered by the query string:
// ?limit=20&startCreatedAt=...&endCreatedAt=...&startUpdatedAt=...&endUpdatedAt=...
// Every parameter is optional. Times are RFC3339.
func (h *NoteHandler) Query(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r.Context())
	h.logger.Debug("raw query", "query", r.URL.Query())
	p := paramParser{q: r.URL.Query()}
	query := model.NoteQuery{
		Limit:          p.Int("limit", maxNotesPerRequest),
		StartCreatedAt: p.Time("startCreatedAt"),
		EndCreatedAt:   p.Time("endCreatedAt"),
		StartUpdatedAt: p.Time("startUpdatedAt"),
		EndUpdatedAt:   p.Time("endUpdatedAt"),
	}
	h.logger.Debug("Note query parameters", "query", query)
	if p.err != nil {
		http.Error(w, p.err.Error(), http.StatusBadRequest)
		return
	}
	if query.Limit < 1 || query.Limit > maxNotesPerRequest {
		http.Error(w, "limit must be between 1 and 100", http.StatusBadRequest)
		return
	}

	notes, err := h.noteRepo.Query(r.Context(), userID, query)
	if err != nil {
		h.logger.Error("note query", "err", err, "user_id", userID)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	h.logger.Debug("Query process has ended!", "notes", notes)
	writeJSON(w, h.logger, http.StatusOK, notes)
}

// Delete removes the notes whose IDs are in the query string: ?id=a&id=b.
// Either all notes are deleted, or none.
func (h *NoteHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r.Context())
	var ids []string
	if err := json.NewDecoder(r.Body).Decode(&ids); err != nil {
		h.logger.Warn("note delete:", "err", err)
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if len(ids) == 0 {
		http.Error(w, "At least one id is required", http.StatusBadRequest)
		return
	}
	if len(ids) > maxNotesPerRequest {
		http.Error(w, "Too many ids in one request", http.StatusBadRequest)
		return
	}
	for _, id := range ids {
		if !validUUID(id) {
			http.Error(w, "Invalid note id: "+id, http.StatusBadRequest)
			return
		}
	}

	err := h.noteRepo.Delete(r.Context(), userID, ids)
	if errors.Is(err, repository.ErrNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		h.logger.Error("note delete", "err", err, "user_id", userID, "note_ids", ids)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
