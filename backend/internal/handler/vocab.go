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

// maxVocabsPerRequest caps how many vocabs one create request may contain.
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

// Create adds one vocab entry from a JSON body.
func (h *VocabHandler) Create(w http.ResponseWriter, r *http.Request) {
	userId := userIDFrom(r.Context())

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

	if len(vocabs) > maxVocabsPerRequest {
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

	saved, err := h.vocabRepo.Create(r.Context(), userId, vocabs)
	if errors.Is(err, repository.ErrNoteExists) {
		http.Error(w, err.Error(), http.StatusConflict)
	}
	if err != nil {
		h.logger.Error("vocab create: failed to create vocab", "err", err)
		http.Error(w, "Failed to create vocab", http.StatusInternalServerError)
		return
	}

	// TODO: decode body, validate, h.vocabRepo.Create, writeJSON 201
	http.Error(w, "Not implemented", http.StatusNotImplemented)
}

// Get returns the vocab entry with the ID in the path.
func (h *VocabHandler) Get(w http.ResponseWriter, r *http.Request) {
	// TODO: r.PathValue("id"), validUUID, h.vocabRepo.Get, writeJSON 200 (404 on ErrNotFound)
	http.Error(w, "Not implemented", http.StatusNotImplemented)
}

// Search returns the vocab entries matching ?q=.
func (h *VocabHandler) Search(w http.ResponseWriter, r *http.Request) {
	// TODO: r.URL.Query().Get("q"), h.vocabRepo.Search, writeJSON 200
	http.Error(w, "Not implemented", http.StatusNotImplemented)
}

// Delete removes the vocab entry with the ID in the path.
func (h *VocabHandler) Delete(w http.ResponseWriter, r *http.Request) {
	// TODO: r.PathValue("id"), validUUID, h.vocabRepo.Delete, 204
	http.Error(w, "Not implemented", http.StatusNotImplemented)
}
