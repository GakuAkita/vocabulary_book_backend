package handler

import (
	"log/slog"
	"net/http"

	"vocabbackend/internal/repository"
)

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
