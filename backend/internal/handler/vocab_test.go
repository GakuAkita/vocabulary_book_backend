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
	testVocabA = "1a2b3c4d-5e6f-4a70-8b81-92a3b4c5d6e7"
	testVocabB = "7e6d5c4b-3a2f-4e10-9d8c-7b6a5f4e3d2c"
)

// fakeVocabRepo is an in-memory VocabRepository for tests.
// It records what it received, and returns err if it is set.
type fakeVocabRepo struct {
	err error

	createCalls     int
	gotUserID       string
	gotVocabs       []model.Vocab
	gotSkipExisting bool
	gotIDs          []string

	vocabs []model.Vocab // what Get returns
}

func (f *fakeVocabRepo) Create(ctx context.Context, userID string, vocabs []model.Vocab, skipExisting bool) ([]model.Vocab, error) {
	f.createCalls++
	f.gotUserID = userID
	f.gotVocabs = vocabs
	f.gotSkipExisting = skipExisting
	if f.err != nil {
		return nil, f.err
	}
	now := time.Now()
	saved := make([]model.Vocab, len(vocabs))
	for i, v := range vocabs {
		v.CreatedAt, v.UpdatedAt = now, now
		saved[i] = v
	}
	return saved, nil
}

func (f *fakeVocabRepo) Update(ctx context.Context, userID string, vocabs []model.Vocab) ([]model.Vocab, error) {
	return nil, nil
}

func (f *fakeVocabRepo) Get(ctx context.Context, userID string, ids []string) ([]model.Vocab, error) {
	f.gotUserID = userID
	f.gotIDs = ids
	if f.err != nil {
		return nil, f.err
	}
	return f.vocabs, nil
}

func (f *fakeVocabRepo) Delete(ctx context.Context, userID string, ids []string) error {
	return nil
}

func (f *fakeVocabRepo) Query(ctx context.Context, userID string, query model.VocabQuery) ([]model.Vocab, error) {
	return nil, nil
}

func newTestVocabHandler(repo *fakeVocabRepo) *VocabHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewVocabHandler(logger, repo)
}

func doCreateVocabs(h *VocabHandler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/vocab/", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.Create(rec, withUser(req))
	return rec
}

// ------- Create -------

func TestVocabCreate_Success(t *testing.T) {
	repo := &fakeVocabRepo{}
	h := newTestVocabHandler(repo)

	// Example sentences and comment are optional; only the word is required.
	body := fmt.Sprintf(`[
		{"id":%q,"word":"apple","example_sentences":"I ate an apple.","comment":"fruit"},
		{"id":%q,"word":"banana"}
	]`, testVocabA, testVocabB)
	rec := doCreateVocabs(h, body)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusCreated, rec.Body)
	}
	if repo.gotUserID != testUserID {
		t.Errorf("repo got user ID %q, want %q", repo.gotUserID, testUserID)
	}

	var got []model.Vocab
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(got) != 2 || got[0].ID != testVocabA || got[1].ID != testVocabB {
		t.Fatalf("response = %+v, want vocabs %s and %s in order", got, testVocabA, testVocabB)
	}
	if got[0].Word != "apple" || got[0].ExampleSentences != "I ate an apple." || got[0].Comment != "fruit" {
		t.Errorf("first vocab = %+v, want word, example sentences and comment kept", got[0])
	}
}

// Only ?onConflict=skip asks the repository to skip existing IDs.
func TestVocabCreate_OnConflict(t *testing.T) {
	for query, want := range map[string]bool{"": false, "?onConflict=skip": true, "?onConflict=other": false} {
		repo := &fakeVocabRepo{}
		body := fmt.Sprintf(`[{"id":%q,"word":"apple"}]`, testVocabA)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/vocab/"+query, strings.NewReader(body))
		rec := httptest.NewRecorder()
		newTestVocabHandler(repo).Create(rec, withUser(req))

		if rec.Code != http.StatusCreated {
			t.Errorf("query %q: status = %d, want %d", query, rec.Code, http.StatusCreated)
		}
		if repo.gotSkipExisting != want {
			t.Errorf("query %q: skipExisting = %v, want %v", query, repo.gotSkipExisting, want)
		}
	}
}

// Requests that must be rejected before reaching the database.
func TestVocabCreate_BadRequest(t *testing.T) {
	tooMany := make([]string, maxVocabsPerCreate+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf(`{"id":"%08d-0000-4000-8000-000000000000","word":"x"}`, i)
	}

	tests := []struct {
		name string
		body string
		want int
	}{
		{"invalid json", `not json`, http.StatusBadRequest},
		{"single object, not array", fmt.Sprintf(`{"id":%q,"word":"apple"}`, testVocabA), http.StatusBadRequest},
		{"empty array", `[]`, http.StatusBadRequest},
		{"too many vocabs", "[" + strings.Join(tooMany, ",") + "]", http.StatusRequestEntityTooLarge},

		// id checks
		{"missing id", `[{"word":"apple"}]`, http.StatusBadRequest},
		{"invalid id", `[{"id":"abc","word":"apple"}]`, http.StatusBadRequest},
		{"id without dashes", `[{"id":"1a2b3c4d5e6f4a708b8192a3b4c5d6e7","word":"apple"}]`, http.StatusBadRequest},
		{"second id invalid", fmt.Sprintf(`[{"id":%q,"word":"a"},{"id":"abc","word":"b"}]`, testVocabA), http.StatusBadRequest},
		{"duplicate id", fmt.Sprintf(`[{"id":%q,"word":"a"},{"id":%q,"word":"b"}]`, testVocabA, testVocabA), http.StatusBadRequest},

		// word checks
		{"missing word", fmt.Sprintf(`[{"id":%q,"comment":"no word"}]`, testVocabA), http.StatusBadRequest},
		{"empty word", fmt.Sprintf(`[{"id":%q,"word":""}]`, testVocabA), http.StatusBadRequest},
		{"blank word", fmt.Sprintf(`[{"id":%q,"word":" \t\n "}]`, testVocabA), http.StatusBadRequest},
		{"second word empty", fmt.Sprintf(`[{"id":%q,"word":"a"},{"id":%q,"word":""}]`, testVocabA, testVocabB), http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeVocabRepo{}
			rec := doCreateVocabs(newTestVocabHandler(repo), tt.body)

			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d; body = %s", rec.Code, tt.want, rec.Body)
			}
			if repo.createCalls != 0 {
				t.Errorf("repo.Create was called %d times, want 0", repo.createCalls)
			}
		})
	}
}

func TestVocabCreate_RepoErrors(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		want     int
		wantBody string
	}{
		{"id already exists", fmt.Errorf("vocab %s: %w", testVocabA, repository.ErrNoteExists), http.StatusConflict, "already exists"},
		{"database error", errors.New("connection lost"), http.StatusInternalServerError, "Failed to create vocab"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newTestVocabHandler(&fakeVocabRepo{err: tt.err})
			rec := doCreateVocabs(h, fmt.Sprintf(`[{"id":%q,"word":"apple"}]`, testVocabA))

			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d; body = %s", rec.Code, tt.want, rec.Body)
			}
			// Exactly one error message, so the client sees one clear reason.
			body := strings.TrimSpace(rec.Body.String())
			if !strings.Contains(body, tt.wantBody) || strings.Count(body, "\n") != 0 {
				t.Errorf("body = %q, want a single message containing %q", body, tt.wantBody)
			}
		})
	}
}

// ------- Get -------

func doGetVocabs(h *VocabHandler, query string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/vocab/"+query, nil)
	rec := httptest.NewRecorder()
	h.Get(rec, withUser(req))
	return rec
}

func TestVocabGet_Success(t *testing.T) {
	repo := &fakeVocabRepo{vocabs: []model.Vocab{{ID: testVocabA, Word: "apple"}}}
	h := newTestVocabHandler(repo)

	rec := doGetVocabs(h, "?id="+testVocabA+"&id="+testVocabB)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body)
	}
	if repo.gotUserID != testUserID {
		t.Errorf("repo got user ID %q, want %q", repo.gotUserID, testUserID)
	}
	if len(repo.gotIDs) != 2 || repo.gotIDs[0] != testVocabA || repo.gotIDs[1] != testVocabB {
		t.Errorf("repo got IDs %v, want [%s %s]", repo.gotIDs, testVocabA, testVocabB)
	}

	var got []model.Vocab
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(got) != 1 || got[0].ID != testVocabA || got[0].Word != "apple" {
		t.Errorf("response = %+v, want only vocab %s", got, testVocabA)
	}
}

// When no vocab matches, the response is [] (not null), so clients can always loop over it.
func TestVocabGet_NoneFound(t *testing.T) {
	h := newTestVocabHandler(&fakeVocabRepo{vocabs: []model.Vocab{}})

	rec := doGetVocabs(h, "?id="+testVocabA)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Errorf("body = %s, want []", body)
	}
}

// Requests that must be rejected before reaching the database.
func TestVocabGet_BadRequest(t *testing.T) {
	tooMany := strings.Repeat("&id="+testVocabA, maxVocabsPerRequest+1)

	tests := []struct {
		name  string
		query string
	}{
		{"no ids", ""},
		{"empty id", "?id="},
		{"invalid id", "?id=abc"},
		{"one valid, one invalid", "?id=" + testVocabA + "&id=abc"},
		{"too many ids", "?" + tooMany[1:]},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeVocabRepo{}
			rec := doGetVocabs(newTestVocabHandler(repo), tt.query)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body)
			}
			if repo.gotIDs != nil {
				t.Errorf("repo.Get was called with %v, want no call", repo.gotIDs)
			}
		})
	}
}

func TestVocabGet_RepoError(t *testing.T) {
	h := newTestVocabHandler(&fakeVocabRepo{err: errors.New("connection lost")})

	rec := doGetVocabs(h, "?id="+testVocabA)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	// The database error must not leak to the client.
	if strings.Contains(rec.Body.String(), "connection lost") {
		t.Errorf("body = %q, leaks the internal error", rec.Body)
	}
}
