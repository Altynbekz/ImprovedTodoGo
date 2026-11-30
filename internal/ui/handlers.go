package ui

import (
	"Altyn/projectOne/internal/api"
	"Altyn/projectOne/internal/auth"
	"Altyn/projectOne/internal/database"
	"Altyn/projectOne/internal/todos"
	"bytes"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

//go:embed templates/*.html
var templateFS embed.FS

const authCookieName = "atelier_token"

type Handler struct {
	cfg  *api.ApiConfig
	tmpl *template.Template
}

type Notice struct {
	Type    string // "info", "success", "error"
	Message string
}

type TaskView struct {
	ID                string
	IndexLabel        string
	TaskName          string
	TaskDesc          string
	HasDeadline       bool
	IsOverdue         bool
	DeadlineFormatted string
	DeadlineInput     string
	CreatedFormatted  string
	Notice            *Notice
}

type PageData struct {
	Authenticated bool
	User          database.User
	Tasks         []TaskView
	TodayDate     string
	PrefillEmail  string
	IsSearch      bool
	OOBCount      bool
	OOBUsername   bool
	Notice        *Notice
}

func NewHandler(cfg *api.ApiConfig) *Handler {
	tmpl := template.Must(template.ParseFS(templateFS, "templates/*.html"))
	return &Handler{
		cfg:  cfg,
		tmpl: tmpl,
	}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServer(http.Dir("assets"))))
	log.Println(`Mapped "GET /assets/" -> StaticAssets`)

	mux.HandleFunc("GET /{$}", h.Home)
	log.Println(`Mapped "GET /" -> ui.Home`)

	mux.HandleFunc("GET /ui/auth/login", h.ShowLoginForm)
	mux.HandleFunc("GET /ui/auth/signup", h.ShowSignupForm)
	mux.HandleFunc("POST /ui/login", h.Login)
	mux.HandleFunc("POST /ui/signup", h.Signup)
	mux.HandleFunc("POST /ui/logout", h.Logout)
	log.Println(`Mapped "/ui/{login,signup,logout}" -> ui.AuthHandlers`)

	mux.HandleFunc("GET /ui/workspace/tasks", h.WorkspaceTasksView)
	mux.HandleFunc("GET /ui/tasks", h.ListTasks)
	mux.HandleFunc("GET /ui/tasks/search", h.SearchTask)
	mux.HandleFunc("POST /ui/tasks", h.CreateTask)
	mux.HandleFunc("GET /ui/tasks/{id}", h.GetTaskItem)
	mux.HandleFunc("GET /ui/tasks/{id}/edit", h.EditTaskForm)
	mux.HandleFunc("PUT /ui/tasks/{id}", h.UpdateTask)
	mux.HandleFunc("DELETE /ui/tasks/{id}", h.DeleteTask)
	log.Println(`Mapped "/ui/tasks*" -> ui.TaskHandlers`)

	mux.HandleFunc("GET /ui/account", h.AccountView)
	mux.HandleFunc("PUT /ui/account", h.UpdateAccount)
	mux.HandleFunc("GET /ui/account/delete-modal", h.DeleteAccountModal)
	mux.HandleFunc("DELETE /ui/account", h.DeleteAccount)
	log.Println(`Mapped "/ui/account*" -> ui.AccountHandlers`)
}

/* ---------- Template & Cookie Helpers ---------- */

func (h *Handler) render(w http.ResponseWriter, status int, name string, data any) {
	var buf bytes.Buffer
	if err := h.tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		log.Printf("template render error (%s): %v", name, err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

func (h *Handler) renderNotice(w http.ResponseWriter, status int, kind, msg string) {
	h.render(w, status, "notice", &Notice{Type: kind, Message: msg})
}

func (h *Handler) renderNoticeOOB(w http.ResponseWriter, kind, msg string) {
	w.Header().Set("HX-Reswap", "none")
	h.render(w, http.StatusOK, "notice_oob", &Notice{Type: kind, Message: msg})
}

func setAuthCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   3600,
	})
}

func clearAuthCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (h *Handler) currentUser(r *http.Request) (database.User, bool) {
	if h.cfg == nil || h.cfg.Db == nil {
		return database.User{}, false
	}
	cookie, err := r.Cookie(authCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return database.User{}, false
	}
	userID, err := auth.ValidateJwt(cookie.Value, h.cfg.SecretKey)
	if err != nil {
		return database.User{}, false
	}
	user, err := h.cfg.Db.GetUserById(r.Context(), userID)
	if err != nil {
		return database.User{}, false
	}
	return user, true
}

func (h *Handler) requireUser(w http.ResponseWriter, r *http.Request) (database.User, bool) {
	user, ok := h.currentUser(r)
	if !ok {
		clearAuthCookie(w)
		if r.Header.Get("HX-Request") == "true" {
			w.Header().Set("HX-Redirect", "/")
			w.WriteHeader(http.StatusUnauthorized)
			return database.User{}, false
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return database.User{}, false
	}
	return user, true
}

func toTaskView(task database.Task, idx int) TaskView {
	tv := TaskView{
		ID:               task.ID.String(),
		IndexLabel:       fmt.Sprintf("%02d", idx+1),
		TaskName:         task.TaskName,
		TaskDesc:         task.TaskDesc,
		CreatedFormatted: task.CreatedAt.Format("Jan 2, 2006"),
	}
	if task.Deadline.Valid {
		tv.HasDeadline = true
		tv.IsOverdue = task.Deadline.Time.Before(time.Now())
		tv.DeadlineFormatted = task.Deadline.Time.Format("Jan 2, 15:04")
		tv.DeadlineInput = task.Deadline.Time.Format("2006-01-02T15:04")
	}
	return tv
}

func toTaskViews(tasks []database.Task) []TaskView {
	views := make([]TaskView, 0, len(tasks))
	for i, t := range tasks {
		views = append(views, toTaskView(t, i))
	}
	return views
}

func parseDeadline(raw string) (sql.NullTime, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return sql.NullTime{}, nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return sql.NullTime{Time: t, Valid: true}, nil
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04", raw, time.Local); err == nil {
		return sql.NullTime{Time: t, Valid: true}, nil
	}
	return sql.NullTime{}, errors.New("invalid deadline format")
}

/* ---------- Page & Auth Handlers ---------- */

func (h *Handler) Home(w http.ResponseWriter, r *http.Request) {
	user, ok := h.currentUser(r)
	if !ok {
		h.render(w, http.StatusOK, "base", PageData{Authenticated: false})
		return
	}

	tasks, err := h.cfg.Db.GetTaskByUserId(r.Context(), user.ID)
	var notice *Notice
	if err != nil {
		notice = &Notice{Type: "error", Message: "Could not load your tasks."}
	}

	h.render(w, http.StatusOK, "base", PageData{
		Authenticated: true,
		User:          user,
		Tasks:         toTaskViews(tasks),
		TodayDate:     time.Now().Format("Monday, January 2"),
		Notice:        notice,
	})
}

func (h *Handler) ShowLoginForm(w http.ResponseWriter, r *http.Request) {
	h.render(w, http.StatusOK, "login_form", PageData{})
}

func (h *Handler) ShowSignupForm(w http.ResponseWriter, r *http.Request) {
	h.render(w, http.StatusOK, "signup_form", PageData{})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.renderNotice(w, http.StatusOK, "error", "Could not parse form.")
		return
	}

	email := strings.TrimSpace(r.FormValue("email"))
	password := r.FormValue("password")

	if !strings.Contains(email, "@") {
		h.renderNotice(w, http.StatusOK, "error", "Invalid email.")
		return
	}
	if len(strings.TrimSpace(password)) < 8 {
		h.renderNotice(w, http.StatusOK, "error", "Password must be at least 8 characters.")
		return
	}

	user, err := h.cfg.Db.GetUserByEmail(r.Context(), email)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.renderNotice(w, http.StatusOK, "error", "Wrong password or email.")
			return
		}
		h.renderNotice(w, http.StatusOK, "error", "Could not sign in right now.")
		return
	}

	ok, err := auth.CheckPassword(password, user.Password)
	if err != nil || !ok {
		h.renderNotice(w, http.StatusOK, "error", "Wrong password or email.")
		return
	}

	token, err := auth.MakeJwt(user.ID, h.cfg.SecretKey, time.Hour)
	if err != nil {
		h.renderNotice(w, http.StatusOK, "error", "Could not create session token.")
		return
	}

	setAuthCookie(w, token)
	w.Header().Set("HX-Redirect", "/")
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) Signup(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.renderNoticeOOB(w, "error", "Could not parse form.")
		return
	}

	firstName := strings.TrimSpace(r.FormValue("first_name"))
	lastName := strings.TrimSpace(r.FormValue("last_name"))
	username := strings.TrimSpace(r.FormValue("username"))
	email := strings.TrimSpace(r.FormValue("email"))
	password := r.FormValue("password")

	if username == "" {
		h.renderNoticeOOB(w, "error", "Username is required.")
		return
	}
	if email == "" || !strings.Contains(email, "@") {
		h.renderNoticeOOB(w, "error", "A valid email is required.")
		return
	}
	if len(strings.TrimSpace(password)) < 8 {
		h.renderNoticeOOB(w, "error", "Password must be at least 8 characters.")
		return
	}

	ctx := r.Context()
	if exists, err := h.cfg.Db.FindUserByEmail(ctx, email); err != nil {
		h.renderNoticeOOB(w, "error", "Could not check existing email.")
		return
	} else if exists {
		h.renderNoticeOOB(w, "error", "An account with that email already exists.")
		return
	}

	if exists, err := h.cfg.Db.FindUserByUsername(ctx, username); err != nil {
		h.renderNoticeOOB(w, "error", "Could not check existing username.")
		return
	} else if exists {
		h.renderNoticeOOB(w, "error", "The username "+username+" already exists.")
		return
	}

	hashed, err := auth.HashPassword(password)
	if err != nil {
		h.renderNoticeOOB(w, "error", "Could not hash password.")
		return
	}

	_, err = h.cfg.Db.CreateUser(ctx, database.CreateUserParams{
		Useraname: username,
		FirstName: firstName,
		LastName:  lastName,
		Email:     email,
		Password:  hashed,
	})
	if err != nil {
		h.renderNoticeOOB(w, "error", "Could not create user.")
		return
	}

	var buf bytes.Buffer
	_ = h.tmpl.ExecuteTemplate(&buf, "login_form", PageData{PrefillEmail: email})
	_ = h.tmpl.ExecuteTemplate(&buf, "notice_oob", &Notice{Type: "success", Message: "Account created successfully. Please sign in."})
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = buf.WriteTo(w)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	clearAuthCookie(w)
	w.Header().Set("HX-Redirect", "/")
	w.WriteHeader(http.StatusOK)
}

/* ---------- Task Handlers ---------- */

func (h *Handler) WorkspaceTasksView(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	tasks, err := h.cfg.Db.GetTaskByUserId(r.Context(), user.ID)
	var notice *Notice
	if err != nil {
		notice = &Notice{Type: "error", Message: "Could not load tasks."}
	}
	h.render(w, http.StatusOK, "tasks_view", PageData{
		User:      user,
		Tasks:     toTaskViews(tasks),
		TodayDate: time.Now().Format("Monday, January 2"),
		Notice:    notice,
	})
}

func (h *Handler) ListTasks(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	tasks, err := h.cfg.Db.GetTaskByUserId(r.Context(), user.ID)
	if err != nil {
		h.renderNoticeOOB(w, "error", "Could not fetch tasks.")
		return
	}
	h.render(w, http.StatusOK, "task_list", PageData{
		Tasks:    toTaskViews(tasks),
		OOBCount: true,
		Notice:   &Notice{},
	})
}

func (h *Handler) SearchTask(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		h.ListTasks(w, r)
		return
	}

	task, err := h.cfg.Db.GetTaskByName(r.Context(), database.GetTaskByNameParams{
		UserID:   user.ID,
		TaskName: name,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.render(w, http.StatusOK, "task_list", PageData{
				Tasks:    nil,
				IsSearch: true,
				OOBCount: true,
				Notice:   &Notice{Type: "info", Message: fmt.Sprintf("No task named %q found.", name)},
			})
			return
		}
		h.renderNoticeOOB(w, "error", "Could not search tasks.")
		return
	}

	h.render(w, http.StatusOK, "task_list", PageData{
		Tasks:    []TaskView{toTaskView(task, 0)},
		IsSearch: true,
		OOBCount: true,
		Notice:   &Notice{},
	})
}

func (h *Handler) CreateTask(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		h.renderNoticeOOB(w, "error", "Could not parse form.")
		return
	}

	ctx := r.Context()
	taskName := strings.TrimSpace(r.FormValue("task_name"))
	taskDesc := strings.TrimSpace(r.FormValue("task_desc"))

	if taskDesc == "" {
		h.renderNoticeOOB(w, "error", "Task description is required.")
		return
	}

	if taskName == "" {
		names, err := h.cfg.Db.GetDefaultName(ctx, user.ID)
		if err != nil {
			h.renderNoticeOOB(w, "error", "Could not generate default task name.")
			return
		}
		if len(names) == 0 {
			taskName = "untitled"
		} else {
			num, err := todos.GetTheLastUntitled(names)
			if err != nil {
				h.renderNoticeOOB(w, "error", "Could not generate default task name.")
				return
			}
			taskName = "untitled" + strconv.Itoa(num)
		}
	}

	deadline, err := parseDeadline(r.FormValue("deadline"))
	if err != nil {
		h.renderNoticeOOB(w, "error", "Invalid deadline format.")
		return
	}

	_, err = h.cfg.Db.CreateTask(ctx, database.CreateTaskParams{
		TaskName: taskName,
		TaskDesc: taskDesc,
		Deadline: deadline,
		UserID:   user.ID,
	})
	if err != nil {
		h.renderNoticeOOB(w, "error", "Could not create task.")
		return
	}

	tasks, err := h.cfg.Db.GetTaskByUserId(ctx, user.ID)
	if err != nil {
		h.renderNoticeOOB(w, "error", "Task created, but failed to refresh list.")
		return
	}

	h.render(w, http.StatusOK, "task_list", PageData{
		Tasks:    toTaskViews(tasks),
		OOBCount: true,
		Notice:   &Notice{Type: "success", Message: "Task was created successfully."},
	})
}

func (h *Handler) GetTaskItem(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	taskID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		h.renderNoticeOOB(w, "error", "Invalid task ID.")
		return
	}
	task, err := h.cfg.Db.GetTaskById(r.Context(), taskID)
	if err != nil || task.UserID != user.ID {
		h.renderNoticeOOB(w, "error", "Task not found.")
		return
	}
	h.render(w, http.StatusOK, "task_item", toTaskView(task, 0))
}

func (h *Handler) EditTaskForm(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	taskID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		h.renderNoticeOOB(w, "error", "Invalid task ID.")
		return
	}
	task, err := h.cfg.Db.GetTaskById(r.Context(), taskID)
	if err != nil || task.UserID != user.ID {
		h.renderNoticeOOB(w, "error", "Task not found.")
		return
	}
	h.render(w, http.StatusOK, "task_edit_form", toTaskView(task, 0))
}

func (h *Handler) UpdateTask(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	taskID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		h.renderNoticeOOB(w, "error", "Invalid task ID.")
		return
	}
	if err := r.ParseForm(); err != nil {
		h.renderNoticeOOB(w, "error", "Could not parse form.")
		return
	}

	ctx := r.Context()
	task, err := h.cfg.Db.GetTaskById(ctx, taskID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.renderNoticeOOB(w, "error", "Task not found.")
			return
		}
		h.renderNoticeOOB(w, "error", "Could not fetch task.")
		return
	}
	if task.UserID != user.ID {
		h.renderNoticeOOB(w, "error", "Not allowed to update this task.")
		return
	}

	taskName := strings.TrimSpace(r.FormValue("task_name"))
	if taskName == "" {
		taskName = task.TaskName
	} else if taskName != task.TaskName {
		exists, err := h.cfg.Db.FindTaskByName(ctx, database.FindTaskByNameParams{
			UserID:   user.ID,
			TaskName: taskName,
		})
		if err != nil {
			h.renderNoticeOOB(w, "error", "Could not check task name.")
			return
		}
		if exists {
			h.renderNoticeOOB(w, "error", "A task with that name already exists.")
			return
		}
	}

	desc := strings.TrimSpace(r.FormValue("task_desc"))
	if desc == "" {
		desc = task.TaskDesc
	}

	deadline := task.Deadline
	if rawDeadline := strings.TrimSpace(r.FormValue("deadline")); rawDeadline != "" {
		parsed, err := parseDeadline(rawDeadline)
		if err != nil {
			h.renderNoticeOOB(w, "error", "Invalid deadline format.")
			return
		}
		deadline = parsed
	}

	updated, err := h.cfg.Db.UpdateTask(ctx, database.UpdateTaskParams{
		TaskName: taskName,
		TaskDesc: desc,
		Deadline: deadline,
		ID:       task.ID,
		UserID:   user.ID,
	})
	if err != nil {
		h.renderNoticeOOB(w, "error", "Could not update task.")
		return
	}

	tv := toTaskView(updated, 0)
	tv.Notice = &Notice{Type: "success", Message: "Task updated successfully."}
	h.render(w, http.StatusOK, "task_item", tv)
}

func (h *Handler) DeleteTask(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	taskID, err := uuid.Parse(strings.TrimSpace(r.PathValue("id")))
	if err != nil {
		h.renderNoticeOOB(w, "error", "Invalid task ID.")
		return
	}

	ctx := r.Context()
	rows, err := h.cfg.Db.DeleteTask(ctx, database.DeleteTaskParams{
		ID:     taskID,
		UserID: user.ID,
	})
	if err != nil {
		h.renderNoticeOOB(w, "error", "Could not delete task.")
		return
	}
	if rows == 0 {
		h.renderNoticeOOB(w, "error", "Task not found.")
		return
	}

	tasks, err := h.cfg.Db.GetTaskByUserId(ctx, user.ID)
	if err != nil {
		h.renderNoticeOOB(w, "error", "Task deleted, but failed to refresh list.")
		return
	}

	h.render(w, http.StatusOK, "task_list", PageData{
		Tasks:    toTaskViews(tasks),
		OOBCount: true,
		Notice:   &Notice{Type: "success", Message: "Task deleted."},
	})
}

/* ---------- Account Handlers ---------- */

func (h *Handler) AccountView(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	h.render(w, http.StatusOK, "account_section", PageData{User: user})
}

func (h *Handler) UpdateAccount(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		h.renderNoticeOOB(w, "error", "Could not parse form.")
		return
	}

	ctx := r.Context()
	newUsername := strings.TrimSpace(r.FormValue("username"))
	if newUsername == "" {
		newUsername = user.Useraname
	} else if newUsername != user.Useraname {
		exists, err := h.cfg.Db.FindUserByUsername(ctx, newUsername)
		if err != nil {
			h.renderNoticeOOB(w, "error", "Could not check username.")
			return
		}
		if exists {
			h.renderNoticeOOB(w, "error", "That username already exists.")
			return
		}
	}

	email := strings.TrimSpace(r.FormValue("email"))
	if email == "" {
		email = user.Email
	} else if email != user.Email {
		exists, err := h.cfg.Db.FindUserByEmail(ctx, email)
		if err != nil {
			h.renderNoticeOOB(w, "error", "Could not check email.")
			return
		}
		if exists {
			h.renderNoticeOOB(w, "error", "That email already exists.")
			return
		}
	}

	firstName := strings.TrimSpace(r.FormValue("first_name"))
	if firstName == "" {
		firstName = user.FirstName
	}
	lastName := strings.TrimSpace(r.FormValue("last_name"))
	if lastName == "" {
		lastName = user.LastName
	}

	passwordHash := user.Password
	if newPassword := strings.TrimSpace(r.FormValue("password")); newPassword != "" {
		if len(newPassword) < 8 {
			h.renderNoticeOOB(w, "error", "Password must be at least 8 characters.")
			return
		}
		same, err := auth.CheckPassword(newPassword, user.Password)
		if err != nil {
			h.renderNoticeOOB(w, "error", "Could not verify password.")
			return
		}
		if same {
			h.renderNoticeOOB(w, "error", "Please enter a new password.")
			return
		}
		passwordHash, err = auth.HashPassword(newPassword)
		if err != nil {
			h.renderNoticeOOB(w, "error", "Could not hash password.")
			return
		}
	}

	err := h.cfg.Db.UpdateUser(ctx, database.UpdateUserParams{
		ID:        user.ID,
		FirstName: firstName,
		LastName:  lastName,
		Email:     email,
		Password:  passwordHash,
		Useraname: newUsername,
	})
	if err != nil {
		h.renderNoticeOOB(w, "error", "Could not update account.")
		return
	}

	user.FirstName = firstName
	user.LastName = lastName
	user.Email = email
	user.Useraname = newUsername

	h.render(w, http.StatusOK, "account_section", PageData{
		User:        user,
		OOBUsername: true,
		Notice:      &Notice{Type: "success", Message: "Account updated successfully."},
	})
}

func (h *Handler) DeleteAccountModal(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	h.render(w, http.StatusOK, "delete_modal", PageData{User: user})
}

func (h *Handler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	if err := h.cfg.Db.DeleteUserById(r.Context(), user.ID); err != nil {
		h.renderNoticeOOB(w, "error", "Could not delete account.")
		return
	}
	clearAuthCookie(w)
	w.Header().Set("HX-Redirect", "/")
	w.WriteHeader(http.StatusOK)
}
