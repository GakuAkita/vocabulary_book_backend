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

// maxVocabsPerCreate caps how many vocabs one create request may contain.
// Larger than the other limits so clients can import CSV/JSON files in chunks.
const maxVocabsPerCreate = 1000

// maxVocabsPerRequest caps how many vocabs any other request may contain or return.
const maxVocabsPerRequest = 100

// VocabHandler handles vocab operations. All methods must be wrapped by RequireAuth,
// which provides the user ID.
type VocabHandler struct {
	logger    *slog.Logger
	vocabRepo repository.VocabRepository
}

func NewVocabHandler(logger *slog.Logger, vocabRepo repository.VocabRepository) *VocabHandler {
	return &VocabHandler{
		logger:    logger,
		vocabRepo: vocabRepo,
	}
}

// Create adds vocab entries from a JSON array (all or nothing).
// Returns 409 if an ID is already used. With ?onConflict=skip, those entries are
// skipped instead, and the response contains only the newly created ones.
func (h *VocabHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r.Context())
	skipExisting := r.URL.Query().Get("onConflict") == "skip"

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MB
	var vocabs []model.Vocab
	if err := json.NewDecoder(r.Body).Decode(&vocabs); err != nil {
		h.logger.Warn("vocab create: invalid body", "err", err)
		http.Error(w, "Invalid request body: expected a JSON array of vocabs", http.StatusBadRequest)
		return
	}
	if len(vocabs) == 0 {
		http.Error(w, "At least one vocab is required", http.StatusBadRequest)
		return
	}

	if len(vocabs) > maxVocabsPerCreate {
		http.Error(w, "Too many vocabs in one request", http.StatusRequestEntityTooLarge)
		return
	}

	/* Check for duplicate vocabs */
	seen := make(map[string]bool, len(vocabs))
	for _, v := range vocabs {
		if !validUUID(v.ID) {
			http.Error(w, "Invalid vocab id: "+v.ID, http.StatusBadRequest)
			return
		}
		if seen[v.ID] {
			http.Error(w, "Duplicate vocab id: "+v.ID, http.StatusBadRequest)
			return
		}
		seen[v.ID] = true
		if strings.TrimSpace(v.Word) == "" {
			// example sentences and comments can be empty, but the word itself cannot be empty
			http.Error(w, "Vocab word cannot be empty", http.StatusBadRequest)
			return
		}
	}

	saved, err := h.vocabRepo.Create(r.Context(), userID, vocabs, skipExisting)
	if errors.Is(err, repository.ErrNoteExists) {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if err != nil {
		h.logger.Error("vocab create: failed to create vocab", "err", err)
		http.Error(w, "Failed to create vocab", http.StatusInternalServerError)
		return
	}
	writeJSON(w, h.logger, http.StatusCreated, saved)
}

// Update replaces existing vocab entries from a JSON array (all or nothing).
// Returns 404 if any ID doesn't exist or belongs to someone else.
func (h *VocabHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r.Context())

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MB
	var vocabs []model.Vocab
	if err := json.NewDecoder(r.Body).Decode(&vocabs); err != nil {
		h.logger.Warn("vocab update: invalid body", "err", err)
		http.Error(w, "Invalid request body: expected a JSON array of vocabs", http.StatusBadRequest)
		return
	}
	if len(vocabs) == 0 {
		http.Error(w, "At least one vocab is required", http.StatusBadRequest)
		return
	}
	if len(vocabs) > maxVocabsPerRequest {
		http.Error(w, "Too many vocabs in one request", http.StatusRequestEntityTooLarge)
		return
	}

	seen := make(map[string]bool, len(vocabs))
	for _, v := range vocabs {
		if !validUUID(v.ID) {
			http.Error(w, "Invalid vocab id: "+v.ID, http.StatusBadRequest)
			return
		}
		if seen[v.ID] {
			http.Error(w, "Duplicate vocab id: "+v.ID, http.StatusBadRequest)
			return
		}
		seen[v.ID] = true
		if strings.TrimSpace(v.Word) == "" {
			http.Error(w, "Word is required for vocab "+v.ID, http.StatusBadRequest)
			return
		}
	}

	saved, err := h.vocabRepo.Update(r.Context(), userID, vocabs)
	if errors.Is(err, repository.ErrNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		h.logger.Error("vocab update", "err", err, "user_id", userID)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, saved)
}

// Get returns the user's vocab entries with the IDs given as ?id=...&id=...
// IDs that don't exist or belong to someone else are left out of the result.
func (h *VocabHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r.Context())
	ids := r.URL.Query()["id"]

	if len(ids) == 0 {
		http.Error(w, "At least one id is required", http.StatusBadRequest)
		return
	}
	if len(ids) > maxVocabsPerRequest {
		http.Error(w, "Too many ids in one request", http.StatusBadRequest)
		return
	}
	for _, id := range ids {
		if !validUUID(id) {
			http.Error(w, "Invalid vocab id: "+id, http.StatusBadRequest)
			return
		}
	}

	vocabs, err := h.vocabRepo.Get(r.Context(), userID, ids)
	if err != nil {
		h.logger.Error("vocab get", "err", err, "user_id", userID)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, h.logger, http.StatusOK, vocabs)
}

// Query returns the user's vocab entries filtered by the query string:
// ?limit=20&text=...&startCreatedAt=...&endCreatedAt=...&startUpdatedAt=...&endUpdatedAt=...
// Every parameter is optional. Times are RFC3339. text matches word, example sentences
// or comment, ignoring case.
func (h *VocabHandler) Query(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r.Context())

	p := paramParser{q: r.URL.Query()}
	query := model.VocabQuery{
		Limit:          p.Int("limit", maxVocabsPerRequest),
		StartCreatedAt: p.Time("startCreatedAt"),
		EndCreatedAt:   p.Time("endCreatedAt"),
		StartUpdatedAt: p.Time("startUpdatedAt"),
		EndUpdatedAt:   p.Time("endUpdatedAt"),
		Text:           p.String("text", "", 100),
	}
	h.logger.Debug("vocab query parameters", "query", query)
	if p.err != nil {
		http.Error(w, p.err.Error(), http.StatusBadRequest)
		return
	}
	if query.Limit < 1 || query.Limit > maxVocabsPerRequest {
		http.Error(w, "limit must be between 1 and 100", http.StatusBadRequest)
		return
	}

	vocabs, err := h.vocabRepo.Query(r.Context(), userID, query)
	if err != nil {
		h.logger.Error("vocab query", "err", err, "user_id", userID)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, h.logger, http.StatusOK, vocabs)
	h.logger.Debug("vocab query result", "count", len(vocabs), "user_id", userID)
}

// Delete removes the vocab entries given as ?id=...&id=... (all or nothing).
func (h *VocabHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r.Context())
	var ids []string
	if err := json.NewDecoder(r.Body).Decode(&ids); err != nil {
		h.logger.Warn("vocab delete: invalid body", "err", err)
		http.Error(w, "Invalid request body: expected a JSON array of ids", http.StatusBadRequest)
		return
	}
	if len(ids) == 0 {
		http.Error(w, "At least one id is required", http.StatusBadRequest)
		return
	}
	if len(ids) > maxVocabsPerRequest {
		http.Error(w, "Too many ids in one request", http.StatusBadRequest)
		return
	}
	for _, id := range ids {
		if !validUUID(id) {
			http.Error(w, "Invalid vocab id: "+id, http.StatusBadRequest)
			return
		}
	}

	err := h.vocabRepo.Delete(r.Context(), userID, ids)
	if errors.Is(err, repository.ErrNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		h.logger.Error("vocab delete", "err", err, "user_id", userID, "vocab_ids", ids)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
