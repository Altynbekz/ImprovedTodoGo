package todos

import (
	"Altyn/projectOne/internal/api"
	"Altyn/projectOne/internal/database"
	"Altyn/projectOne/internal/utils"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

func CreateTODO(cfg *api.ApiConfig) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		userId, err := ValidateRequest(r.Header, cfg.SecretKey)
		if err != nil {
			utils.JsonResponseError(w, http.StatusUnauthorized, "Could not validate the user")
			return
		}

		var req TaskRequest
		ctx := r.Context()
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			utils.JsonResponseError(w, http.StatusBadRequest, "Couldn't decode the request")
			return
		}

		taskName := strings.TrimSpace(req.TaskName)
		if taskName == "" {
			names, err := cfg.Db.GetDefaultName(ctx, userId)
			if err != nil {
				utils.JsonResponseError(w, http.StatusInternalServerError, "Could not fetch tasks")
				return
			}

			if len(names) == 0 {
				taskName = "untitled"
			} else {
				num, err := GetTheLastUntitled(names)
				if err != nil {
					utils.JsonResponseError(w, http.StatusInternalServerError, "Could not generate task name")
					return
				}

				taskName = "untitled " + strconv.Itoa(num)
			}

		}

		if strings.TrimSpace(req.TaskDesc) == "" {
			utils.JsonResponseError(w, http.StatusBadRequest, "Task description is required")
			return
		}
		req.TaskDesc = strings.TrimSpace(req.TaskDesc)

		createTask := database.CreateTaskParams{
			TaskName: taskName,
			TaskDesc: req.TaskDesc,
			UserID:   uuid.UUID(userId),
		}

		createTask.Deadline = sql.NullTime{
			Time:  req.Deadline,
			Valid: !req.Deadline.IsZero(),
		}

		task, err := cfg.Db.CreateTask(ctx, createTask)
		if err != nil {
			utils.JsonResponseError(w, http.StatusInternalServerError, "Couldn't create the task")
			return
		}

		utils.JsonResponse(w, http.StatusCreated, "Task was created successfully", taskToResponse(task))
	})
}

func GetAllTodo(cfg *api.ApiConfig) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username := strings.TrimSpace(r.URL.Query().Get("username"))
		if username == "" {
			utils.JsonResponseError(w, http.StatusBadRequest, "Username is required")
			return
		}

		id, err := ValidateRequest(r.Header, cfg.SecretKey)
		if err != nil {
			utils.JsonResponseError(w, http.StatusUnauthorized, "Could not validate the user")
			return
		}
		ctx := r.Context()

		dbUsername, err := cfg.Db.GetUsernameById(ctx, uuid.UUID(id))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				utils.JsonResponseError(w, http.StatusUnauthorized, "The user with that id was not found")
				return
			}
			utils.JsonResponseError(w, http.StatusInternalServerError, "The function malfunctioned")
			return
		}

		if username != dbUsername {
			utils.JsonResponseError(w, http.StatusForbidden, "Invalid username")
			return
		}

		tasks, err := cfg.Db.GetTaskByUserId(ctx, uuid.UUID(id))
		if err != nil {
			utils.JsonResponseError(w, http.StatusInternalServerError, "Function malfunctioned")
			return
		}

		respond := make([]TaskResponse, 0, len(tasks))
		for _, task := range tasks {
			respond = append(respond, taskToResponse(task))
		}

		utils.JsonResponse(w, http.StatusOK, "The tasks were successfully retrieved", respond)
	})
}

func GetTodoByName(cfg *api.ApiConfig) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := ValidateRequest(r.Header, cfg.SecretKey)
		if err != nil {
			utils.JsonResponseError(w, http.StatusUnauthorized, "Could not validate the user")
			return
		}

		name := strings.TrimSpace(r.PathValue("name"))
		if name == "" {
			utils.JsonResponseError(w, http.StatusBadRequest, "Task name is required")
			return
		}

		ctx := r.Context()
		taskParams := database.GetTaskByNameParams{
			UserID:   id,
			TaskName: name,
		}

		task, err := cfg.Db.GetTaskByName(ctx, taskParams)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				utils.JsonResponseError(w, http.StatusNotFound, "The task was not found")
				return
			}
			utils.JsonResponseError(w, http.StatusInternalServerError, "Could not fetch the data")
			return
		}

		utils.JsonResponse(w, http.StatusOK, "The task was fetched successfully", taskToResponse(task))
	})
}

func UpdateTaskHandler(cfg *api.ApiConfig) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// validate the user
		id, err := ValidateRequest(r.Header, cfg.SecretKey)
		if err != nil {
			utils.JsonResponseError(w, http.StatusUnauthorized, fmt.Sprintf("%v", err))
			return
		}

		req := &TaskRequestToUpdate{}
		if err := json.NewDecoder(r.Body).Decode(req); err != nil {
			utils.JsonResponseError(w, http.StatusBadRequest, "Could not decode the request")
			return
		}

		if req.ID == uuid.Nil {
			utils.JsonResponseError(w, http.StatusBadRequest, "Task ID is required")
			return
		}

		// get the task
		ctx := r.Context()
		task, err := cfg.Db.GetTaskById(ctx, req.ID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				utils.JsonResponseError(w, http.StatusNotFound, "Task not found")
				return
			}
			utils.JsonResponseError(w, http.StatusInternalServerError, "Could not fetch task")
			return
		}

		if task.UserID != id {
			utils.JsonResponseError(w, http.StatusForbidden, "Not allowed to update this task")
			return
		}

		taskName := strings.TrimSpace(req.TaskName)
		if taskName == "" {
			taskName = task.TaskName
		} else if taskName != task.TaskName {
			ok, err := cfg.Db.FindTaskByName(ctx, database.FindTaskByNameParams{
				UserID:   id,
				TaskName: taskName,
			})
			if err != nil {
				utils.JsonResponseError(w, http.StatusInternalServerError, "Could not fetch data")
				return
			}
			if ok {
				utils.JsonResponseError(w, http.StatusConflict, "The name already exists")
				return
			}
		}

		desc := strings.TrimSpace(req.TaskDesc)
		if desc == "" {
			desc = task.TaskDesc
		}

		deadline := task.Deadline
		if !req.Deadline.IsZero() {
			deadline = sql.NullTime{
				Time:  req.Deadline,
				Valid: true,
			}
		}

		updatedTask, err := cfg.Db.UpdateTask(ctx, database.UpdateTaskParams{
			TaskName: taskName,
			TaskDesc: desc,
			Deadline: deadline,
			ID:       task.ID,
			UserID:   id,
		})
		if err != nil {
			utils.JsonResponseError(w, http.StatusInternalServerError, "Could not update task")
			return
		}

		utils.JsonResponse(w, http.StatusOK, "Task was updated successfully", taskToResponse(updatedTask))
	})
}

func DeleteTaskHandler(cfg *api.ApiConfig) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, err := ValidateRequest(r.Header, cfg.SecretKey)
		if err != nil {
			utils.JsonResponseError(w, http.StatusUnauthorized, "Could not validate the user")
			return
		}

		taskID, err := uuid.Parse(strings.TrimSpace(r.PathValue("id")))
		if err != nil {
			utils.JsonResponseError(w, http.StatusBadRequest, "Invalid task ID")
			return
		}

		rows, err := cfg.Db.DeleteTask(r.Context(), database.DeleteTaskParams{
			ID:     taskID,
			UserID: userID,
		})
		if err != nil {
			utils.JsonResponseError(w, http.StatusInternalServerError, "Could not delete task")
			return
		}
		if rows == 0 {
			utils.JsonResponseError(w, http.StatusNotFound, "Task not found")
			return
		}

		utils.RespondWithoutBody(w, http.StatusNoContent)
	})
}
