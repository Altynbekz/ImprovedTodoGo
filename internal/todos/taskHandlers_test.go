package todos

import (
	"Altyn/projectOne/internal/api"
	"Altyn/projectOne/internal/auth"
	"Altyn/projectOne/internal/database"
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

type mockTaskDBState struct {
	getTask     *database.Task
	getErr      error
	nameExists  bool
	findErr     error
	updatedTask *database.Task
	updateErr   error
	deleteRows  int64
	deleteErr   error
}

var (
	registerMockTaskDriverOnce sync.Once
	mockTaskDriverMu           sync.Mutex
	mockTaskState              mockTaskDBState
)

type mockTaskDriver struct{}

func (d *mockTaskDriver) Open(string) (driver.Conn, error) {
	return &mockTaskConn{}, nil
}

type mockTaskConn struct{}

func (c *mockTaskConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not implemented") }
func (c *mockTaskConn) Close() error                        { return nil }
func (c *mockTaskConn) Begin() (driver.Tx, error)           { return nil, errors.New("not implemented") }

func (c *mockTaskConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	mockTaskDriverMu.Lock()
	st := mockTaskState
	mockTaskDriverMu.Unlock()

	if strings.Contains(query, "DeleteTask") {
		if st.deleteErr != nil {
			return nil, st.deleteErr
		}
		return driver.RowsAffected(st.deleteRows), nil
	}
	return nil, errors.New("unexpected exec query: " + query)
}

func (c *mockTaskConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	mockTaskDriverMu.Lock()
	st := mockTaskState
	mockTaskDriverMu.Unlock()

	switch {
	case strings.Contains(query, "GetTaskById"):
		if st.getErr != nil {
			return nil, st.getErr
		}
		if st.getTask == nil {
			return &mockTaskRows{done: true}, nil
		}
		return &mockTaskRows{task: st.getTask}, nil

	case strings.Contains(query, "FindTaskByName"):
		if st.findErr != nil {
			return nil, st.findErr
		}
		return &mockBoolRows{val: st.nameExists}, nil

	case strings.Contains(query, "UpdateTask"):
		if st.updateErr != nil {
			return nil, st.updateErr
		}
		if st.updatedTask == nil {
			return &mockTaskRows{done: true}, nil
		}
		return &mockTaskRows{task: st.updatedTask}, nil
	}

	return nil, errors.New("unexpected query: " + query)
}

type mockTaskRows struct {
	task *database.Task
	done bool
}

func (r *mockTaskRows) Columns() []string {
	return []string{"id", "created_at", "updated_at", "task_name", "task_desc", "deadline", "user_id"}
}

func (r *mockTaskRows) Close() error { return nil }

func (r *mockTaskRows) Next(dest []driver.Value) error {
	if r.done || r.task == nil {
		return io.EOF
	}
	r.done = true
	dest[0] = r.task.ID.String()
	dest[1] = r.task.CreatedAt
	dest[2] = r.task.UpdatedAt
	dest[3] = r.task.TaskName
	dest[4] = r.task.TaskDesc
	if r.task.Deadline.Valid {
		dest[5] = r.task.Deadline.Time
	} else {
		dest[5] = nil
	}
	dest[6] = r.task.UserID.String()
	return nil
}

type mockBoolRows struct {
	val  bool
	done bool
}

func (r *mockBoolRows) Columns() []string { return []string{"exists"} }
func (r *mockBoolRows) Close() error      { return nil }
func (r *mockBoolRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = r.val
	return nil
}

func newMockTaskQueries(t *testing.T, st mockTaskDBState) *database.Queries {
	t.Helper()
	registerMockTaskDriverOnce.Do(func() {
		sql.Register("mocktaskdb", &mockTaskDriver{})
	})

	mockTaskDriverMu.Lock()
	mockTaskState = st
	mockTaskDriverMu.Unlock()

	db, err := sql.Open("mocktaskdb", "")
	if err != nil {
		t.Fatalf("failed to open mock task db: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	return database.New(db)
}

func TestUpdateTaskHandler(t *testing.T) {
	secret := "test-secret-key"
	userID := uuid.New()
	otherUserID := uuid.New()
	taskID := uuid.New()

	validToken, err := auth.MakeJwt(userID, secret, time.Hour)
	if err != nil {
		t.Fatalf("failed to create token: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	existingDeadline := now.Add(24 * time.Hour)

	existingTask := &database.Task{
		ID:        taskID,
		CreatedAt: now,
		UpdatedAt: now,
		TaskName:  "Original Task",
		TaskDesc:  "Original description",
		Deadline:  sql.NullTime{Time: existingDeadline, Valid: true},
		UserID:    userID,
	}

	updatedTask := &database.Task{
		ID:        taskID,
		CreatedAt: now,
		UpdatedAt: now.Add(time.Minute),
		TaskName:  "Original Task",
		TaskDesc:  "Updated description",
		Deadline:  sql.NullTime{Time: existingDeadline, Valid: true},
		UserID:    userID,
	}

	tests := []struct {
		name       string
		token      string
		body       string
		dbState    mockTaskDBState
		wantStatus int
		checkResp  func(t *testing.T, data json.RawMessage)
	}{
		{
			name:       "missing token",
			token:      "",
			body:       `{}`,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "malformed JSON",
			token:      validToken,
			body:       `{`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "missing task id",
			token:      validToken,
			body:       `{"task_name":"New Name"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "task not found",
			token:      validToken,
			body:       `{"id":"` + taskID.String() + `","task_desc":"Updated"}`,
			dbState:    mockTaskDBState{getTask: nil},
			wantStatus: http.StatusNotFound,
		},
		{
			name:  "forbidden when task belongs to another user",
			token: validToken,
			body:  `{"id":"` + taskID.String() + `","task_desc":"Updated"}`,
			dbState: mockTaskDBState{
				getTask: &database.Task{
					ID:       taskID,
					TaskName: "Other Task",
					TaskDesc: "Other desc",
					UserID:   otherUserID,
				},
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name:  "conflict on duplicate task name",
			token: validToken,
			body:  `{"id":"` + taskID.String() + `","task_name":"Already Taken"}`,
			dbState: mockTaskDBState{
				getTask:    existingTask,
				nameExists: true,
			},
			wantStatus: http.StatusConflict,
		},
		{
			name:  "successful partial update preserving name and deadline",
			token: validToken,
			body:  `{"id":"` + taskID.String() + `","task_desc":"Updated description"}`,
			dbState: mockTaskDBState{
				getTask:     existingTask,
				updatedTask: updatedTask,
			},
			wantStatus: http.StatusOK,
			checkResp: func(t *testing.T, data json.RawMessage) {
				var resp TaskResponse
				if err := json.Unmarshal(data, &resp); err != nil {
					t.Fatalf("failed to unmarshal TaskResponse: %v", err)
				}
				if resp.TaskName != "Original Task" {
					t.Fatalf("got task_name %q, want %q", resp.TaskName, "Original Task")
				}
				if resp.TaskDesc != "Updated description" {
					t.Fatalf("got task_desc %q, want %q", resp.TaskDesc, "Updated description")
				}
				if resp.Deadline == nil || !resp.Deadline.Equal(existingDeadline) {
					t.Fatalf("expected existing deadline %v to be preserved, got %v", existingDeadline, resp.Deadline)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &api.ApiConfig{
				Db:        newMockTaskQueries(t, tc.dbState),
				SecretKey: secret,
			}

			req := httptest.NewRequest(http.MethodPut, "/api/todo", bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			rec := httptest.NewRecorder()

			UpdateTaskHandler(cfg).ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("got status %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}

			var response struct {
				Code    int             `json:"code"`
				Comment string          `json:"comment"`
				Data    json.RawMessage `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatalf("response is not valid JSON: %v", err)
			}
			if response.Code != tc.wantStatus {
				t.Fatalf("got response code %d, want %d", response.Code, tc.wantStatus)
			}
			if tc.checkResp != nil {
				tc.checkResp(t, response.Data)
			}
		})
	}
}

func TestDeleteTaskHandler(t *testing.T) {
	secret := "test-secret-key"
	userID := uuid.New()
	taskID := uuid.New()

	validToken, err := auth.MakeJwt(userID, secret, time.Hour)
	if err != nil {
		t.Fatalf("failed to create token: %v", err)
	}

	tests := []struct {
		name       string
		pathID     string
		token      string
		dbState    mockTaskDBState
		wantStatus int
	}{
		{
			name:       "missing token",
			pathID:     taskID.String(),
			token:      "",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "invalid task id",
			pathID:     "not-a-uuid",
			token:      validToken,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "task not found or owned by another user",
			pathID:     taskID.String(),
			token:      validToken,
			dbState:    mockTaskDBState{deleteRows: 0},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "database error",
			pathID:     taskID.String(),
			token:      validToken,
			dbState:    mockTaskDBState{deleteErr: errors.New("db failure")},
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "successful delete",
			pathID:     taskID.String(),
			token:      validToken,
			dbState:    mockTaskDBState{deleteRows: 1},
			wantStatus: http.StatusNoContent,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &api.ApiConfig{
				Db:        newMockTaskQueries(t, tc.dbState),
				SecretKey: secret,
			}

			mux := http.NewServeMux()
			mux.Handle("DELETE /api/todo/{id}", DeleteTaskHandler(cfg))

			req := httptest.NewRequest(http.MethodDelete, "/api/todo/"+tc.pathID, nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			rec := httptest.NewRecorder()

			mux.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("got status %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
		})
	}
}
