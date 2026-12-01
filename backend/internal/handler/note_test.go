package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vocabbackend/internal/model"
	"vocabbackend/internal/repository"
)

const (
	testUserID = "user-1"
	testNoteA  = "3f2a1b4c-0d5e-4f60-8a7b-9c0d1e2f3a4b"
	testNoteB  = "9b1c2d3e-4f50-4a6b-8c7d-0e1f2a3b4c5d"
)

// fakeNoteRepo is an in-memory NoteRepository for tests.
// It records what it received, and returns err if it is set.
type fakeNoteRepo struct {
	err error

	createCalls int
	gotUserID   string
	gotNotes    []model.Note
	gotIDs      []string
	gotQuery    *model.NoteQuery // nil until Query is called

	notes []model.Note // what Get and Query return
}

func (f *fakeNoteRepo) Create(ctx context.Context, userID string, notes []model.Note) ([]model.Note, error) {
	f.createCalls++
	f.gotUserID = userID
	f.gotNotes = notes
	if f.err != nil {
		return nil, f.err
	}
	now := time.Now()
	saved := make([]model.Note, len(notes))
	for i, n := range notes {
		saved[i] = model.Note{ID: n.ID, Text: n.Text, CreatedAt: now, UpdatedAt: now}
	}
	return saved, nil
}

func (f *fakeNoteRepo) Update(ctx context.Context, userID string, notes []model.Note) ([]model.Note, error) {
	return nil, nil
}

func (f *fakeNoteRepo) Get(ctx context.Context, userID string, ids []string) ([]model.Note, error) {
	f.gotUserID = userID
	f.gotIDs = ids
	if f.err != nil {
		return nil, f.err
	}
	return f.notes, nil
}

func (f *fakeNoteRepo) Query(ctx context.Context, userID string, query model.NoteQuery) ([]model.Note, error) {
	f.gotUserID = userID
	f.gotQuery = &query
	if f.err != nil {
		return nil, f.err
	}
	return f.notes, nil
}

func (f *fakeNoteRepo) Delete(ctx context.Context, userID string, ids []string) error {
	return nil
}

func newTestNoteHandler(repo *fakeNoteRepo) *NoteHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewNoteHandler(logger, repo)
}

// withUser adds the user ID to the request, as RequireAuth would.
func withUser(req *http.Request) *http.Request {
	ctx := context.WithValue(req.Context(), userIDKey{}, testUserID)
	return req.WithContext(ctx)
}

func doCreateNotes(h *NoteHandler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/note/", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.Create(rec, withUser(req))
	return rec
}

func doGetNotes(h *NoteHandler, query string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/note/"+query, nil)
	rec := httptest.NewRecorder()
	h.Get(rec, withUser(req))
	return rec
}

// ------- Create -------

func TestNoteCreate_Success(t *testing.T) {
	repo := &fakeNoteRepo{}
	h := newTestNoteHandler(repo)

	body := fmt.Sprintf(`[{"id":%q,"text":"apple"},{"id":%q,"text":"banana"}]`, testNoteA, testNoteB)
	rec := doCreateNotes(h, body)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusCreated, rec.Body)
	}
	if repo.gotUserID != testUserID {
		t.Errorf("repo got user ID %q, want %q", repo.gotUserID, testUserID)
	}

	var got []model.Note
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(got) != 2 || got[0].ID != testNoteA || got[1].ID != testNoteB {
		t.Errorf("response = %+v, want notes %s and %s in order", got, testNoteA, testNoteB)
	}
}

// Requests that must be rejected before reaching the database.
func TestNoteCreate_BadRequest(t *testing.T) {
	tooMany := make([]string, maxNotesPerRequest+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf(`{"id":"%08d-0000-4000-8000-000000000000","text":"x"}`, i)
	}

	tests := []struct {
		name string
		body string
		want int
	}{
		{"invalid json", `not json`, http.StatusBadRequest},
		{"single object, not array", fmt.Sprintf(`{"id":%q,"text":"apple"}`, testNoteA), http.StatusBadRequest},
		{"empty array", `[]`, http.StatusBadRequest},
		{"too many notes", "[" + strings.Join(tooMany, ",") + "]", http.StatusRequestEntityTooLarge},
		{"missing id", `[{"text":"apple"}]`, http.StatusBadRequest},
		{"invalid id", `[{"id":"abc","text":"apple"}]`, http.StatusBadRequest},
		{"duplicate id", fmt.Sprintf(`[{"id":%q,"text":"a"},{"id":%q,"text":"b"}]`, testNoteA, testNoteA), http.StatusBadRequest},
		{"empty text", fmt.Sprintf(`[{"id":%q,"text":"   "}]`, testNoteA), http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeNoteRepo{}
			rec := doCreateNotes(newTestNoteHandler(repo), tt.body)

			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d; body = %s", rec.Code, tt.want, rec.Body)
			}
			if repo.createCalls != 0 {
				t.Errorf("repo.Create was called %d times, want 0", repo.createCalls)
			}
		})
	}
}

func TestNoteCreate_RepoErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"id already exists", fmt.Errorf("note %s: %w", testNoteA, repository.ErrNoteExists), http.StatusConflict},
		{"database error", errors.New("connection lost"), http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newTestNoteHandler(&fakeNoteRepo{err: tt.err})
			rec := doCreateNotes(h, fmt.Sprintf(`[{"id":%q,"text":"apple"}]`, testNoteA))

			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d; body = %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
}

// ------- Get -------

func TestNoteGet_Success(t *testing.T) {
	repo := &fakeNoteRepo{notes: []model.Note{{ID: testNoteA, Text: "apple"}}}
	h := newTestNoteHandler(repo)

	rec := doGetNotes(h, "?id="+testNoteA+"&id="+testNoteB)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body)
	}
	if repo.gotUserID != testUserID {
		t.Errorf("repo got user ID %q, want %q", repo.gotUserID, testUserID)
	}
	if len(repo.gotIDs) != 2 || repo.gotIDs[0] != testNoteA || repo.gotIDs[1] != testNoteB {
		t.Errorf("repo got IDs %v, want [%s %s]", repo.gotIDs, testNoteA, testNoteB)
	}

	var got []model.Note
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(got) != 1 || got[0].ID != testNoteA {
		t.Errorf("response = %+v, want only note %s", got, testNoteA)
	}
}

// When no note matches, the response is [] (not null), so clients can always loop over it.
func TestNoteGet_NoneFound(t *testing.T) {
	h := newTestNoteHandler(&fakeNoteRepo{notes: []model.Note{}})

	rec := doGetNotes(h, "?id="+testNoteA)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Errorf("body = %s, want []", body)
	}
}

func TestNoteGet_BadRequest(t *testing.T) {
	tooMany := strings.Repeat("&id="+testNoteA, maxNotesPerRequest+1)

	tests := []struct {
		name  string
		query string
	}{
		{"no ids", ""},
		{"invalid id", "?id=abc"},
		{"one valid, one invalid", "?id=" + testNoteA + "&id=abc"},
		{"too many ids", "?" + tooMany[1:]},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeNoteRepo{}
			rec := doGetNotes(newTestNoteHandler(repo), tt.query)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body)
			}
			if repo.gotIDs != nil {
				t.Errorf("repo.Get was called with %v, want no call", repo.gotIDs)
			}
		})
	}
}

func TestNoteGet_RepoError(t *testing.T) {
	h := newTestNoteHandler(&fakeNoteRepo{err: errors.New("connection lost")})

	rec := doGetNotes(h, "?id="+testNoteA)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

// ------- Query -------

func doQueryNotes(h *NoteHandler, query string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/note/query/"+query, nil)
	rec := httptest.NewRecorder()
	h.Query(rec, withUser(req))
	return rec
}

func TestNoteQuery_Success(t *testing.T) {
	repo := &fakeNoteRepo{notes: []model.Note{{ID: testNoteA, Text: "apple"}}}
	h := newTestNoteHandler(repo)

	rec := doQueryNotes(h, "?limit=20"+
		"&start_created_at=2026-11-01T00:00:00Z&end_created_at=2026-11-30T00:00:00Z"+
		"&start_updated_at=2026-11-02T00:00:00Z&end_updated_at=2026-11-29T00:00:00Z")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body)
	}
	if repo.gotUserID != testUserID {
		t.Errorf("repo got user ID %q, want %q", repo.gotUserID, testUserID)
	}

	want := model.NoteQuery{
		Limit:          20,
		StartCreatedAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		EndCreatedAt:   time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
		StartUpdatedAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC),
		EndUpdatedAt:   time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC),
	}
	got := repo.gotQuery
	if got == nil {
		t.Fatal("repo.Query was not called")
	}
	if got.Limit != want.Limit ||
		!got.StartCreatedAt.Equal(want.StartCreatedAt) || !got.EndCreatedAt.Equal(want.EndCreatedAt) ||
		!got.StartUpdatedAt.Equal(want.StartUpdatedAt) || !got.EndUpdatedAt.Equal(want.EndUpdatedAt) {
		t.Errorf("repo got query %+v, want %+v", *got, want)
	}

	var notes []model.Note
	if err := json.NewDecoder(rec.Body).Decode(&notes); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(notes) != 1 || notes[0].ID != testNoteA {
		t.Errorf("response = %+v, want only note %s", notes, testNoteA)
	}
}

// With no parameters, limit is the max and every time filter is off (zero).
func TestNoteQuery_Defaults(t *testing.T) {
	repo := &fakeNoteRepo{notes: []model.Note{}}
	h := newTestNoteHandler(repo)

	rec := doQueryNotes(h, "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body)
	}
	if repo.gotQuery == nil {
		t.Fatal("repo.Query was not called")
	}
	if want := (model.NoteQuery{Limit: maxNotesPerRequest}); *repo.gotQuery != want {
		t.Errorf("repo got query %+v, want %+v", *repo.gotQuery, want)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Errorf("body = %s, want []", body)
	}
}

func TestNoteQuery_BadRequest(t *testing.T) {
	tests := []struct {
		name  string
		query string
	}{
		{"limit not a number", "?limit=abc"},
		{"limit zero", "?limit=0"},
		{"limit negative", "?limit=-1"},
		{"limit too large", fmt.Sprintf("?limit=%d", maxNotesPerRequest+1)},
		{"invalid start_created_at", "?start_created_at=yesterday"},
		{"invalid end_created_at", "?end_created_at=2026-11-30"},
		{"invalid start_updated_at", "?start_updated_at=abc"},
		{"invalid end_updated_at", "?end_updated_at=abc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeNoteRepo{}
			rec := doQueryNotes(newTestNoteHandler(repo), tt.query)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body)
			}
			if repo.gotQuery != nil {
				t.Errorf("repo.Query was called with %+v, want no call", *repo.gotQuery)
			}
		})
	}
}

func TestNoteQuery_RepoError(t *testing.T) {
	h := newTestNoteHandler(&fakeNoteRepo{err: errors.New("connection lost")})

	rec := doQueryNotes(h, "")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}
