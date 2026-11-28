package handler

import (
	"log/slog"
	"vocabbackend/internal/repository"
)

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
