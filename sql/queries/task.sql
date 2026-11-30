-- name: CreateTask :one
insert into tasks(id, created_at, updated_at, task_name,task_desc,deadline, user_id)
values(
    gen_random_uuid(),
    now(),
    now(),
    $1,
    $2,
    $3,
    $4
    )
returning *;

-- name: GetTaskByUserId :many
select * from tasks where user_id = $1;

-- name: GetDefaultName :many
select task_name from tasks where user_id = $1 and task_name like 'untitled%';

-- name: GetTaskByName :one
select * from tasks where user_id = $1 and task_name = $2;

-- name: FindTaskByName :one
select exists (select 1 from tasks where user_id = $1 and task_name = $2);

-- name: GetTaskById :one
select * from tasks where id = $1;

-- name: DeleteTask :execrows
delete from tasks where id = $1 and user_id = $2;
-- name: UpdateTask :one
update tasks
set task_name = $1,
    task_desc = $2,
    deadline = $3,
    updated_at = now()
where id = $4 and user_id = $5
returning *;