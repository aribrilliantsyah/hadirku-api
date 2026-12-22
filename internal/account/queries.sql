-- name: LoginUser :one
SELECT * FROM users WHERE username=$1 AND active FOR UPDATE;
-- name: NewSession :exec
INSERT INTO sessions(digest,user_id,expires_at) VALUES ($1,$2,now()+interval '12 hours');
-- name: Identity :one
SELECT u.id,u.role FROM sessions s JOIN users u ON u.id=s.user_id WHERE digest=$1 AND expires_at>now() AND u.active;
-- name: Logout :exec
DELETE FROM sessions WHERE digest=$1;
-- name: Revoke :exec
DELETE FROM sessions WHERE user_id=$1;
-- name: DeleteExpired :exec
DELETE FROM sessions WHERE expires_at<=now();
-- name: SeedUser :exec
INSERT INTO users(username,name,role,email,password_hash,can_wfh,user_code,phone,address,description,started_work_at)
VALUES(sqlc.arg(username),sqlc.arg(name),sqlc.arg(role),sqlc.arg(email),sqlc.arg(password_hash),sqlc.arg(can_wfh),sqlc.arg(code)::text,sqlc.arg(phone),sqlc.arg(address),sqlc.arg(description),sqlc.arg(start_date)::text::date) ON CONFLICT(username) DO NOTHING;
-- name: ExistsUsername :one
SELECT EXISTS(SELECT 1 FROM users WHERE username=$1);
-- name: CreateUser :one
INSERT INTO users(username,name,role,email,password_hash,can_wfh,device_required,user_code,phone,address,description,started_work_at,profile_picture,supervisor_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) RETURNING id;
-- supervisor=0 lists people without a supervisor.
-- name: ListUsers :many
SELECT u.id,u.username,u.name,u.email,u.role,u.can_wfh,u.active,u.device_required,u.user_code,u.phone,u.address,u.description,u.started_work_at,u.profile_picture,u.supervisor_id,
 s.name AS supervisor_name,(u.device_id IS NOT NULL)::bool AS device_bound,(SELECT count(*) FROM users r WHERE r.supervisor_id=u.id AND r.active)::int AS reports
FROM users u LEFT JOIN users s ON s.id=u.supervisor_id
WHERE (sqlc.narg(active)::bool IS NULL OR u.active=sqlc.narg(active)) AND (sqlc.narg(role)::text IS NULL OR u.role=sqlc.narg(role))
 AND (sqlc.narg(supervisor)::bigint IS NULL OR (sqlc.narg(supervisor)=0 AND u.supervisor_id IS NULL) OR u.supervisor_id=sqlc.narg(supervisor))
 AND (sqlc.narg(q)::text IS NULL OR u.name ILIKE sqlc.narg(q) OR u.username ILIKE sqlc.narg(q) OR u.email ILIKE sqlc.narg(q) OR u.user_code ILIKE sqlc.narg(q))
ORDER BY CASE WHEN sqlc.arg(sort)::text='name' THEN lower(u.name) END, CASE WHEN sqlc.arg(sort)::text='newest' THEN u.id END DESC, u.id
LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);
-- name: CountUsers :one
SELECT count(*) FROM users u
WHERE (sqlc.narg(active)::bool IS NULL OR u.active=sqlc.narg(active)) AND (sqlc.narg(role)::text IS NULL OR u.role=sqlc.narg(role))
 AND (sqlc.narg(supervisor)::bigint IS NULL OR (sqlc.narg(supervisor)=0 AND u.supervisor_id IS NULL) OR u.supervisor_id=sqlc.narg(supervisor))
 AND (sqlc.narg(q)::text IS NULL OR u.name ILIKE sqlc.narg(q) OR u.username ILIKE sqlc.narg(q) OR u.email ILIKE sqlc.narg(q) OR u.user_code ILIKE sqlc.narg(q));
-- The whole active hierarchy in one call (id, name, role, supervisor), for the org chart and pickers.
-- name: Hierarchy :many
SELECT id,name,role,supervisor_id FROM users WHERE active AND (supervisor_id IS NOT NULL OR EXISTS(SELECT 1 FROM users r WHERE r.supervisor_id=users.id AND r.active)) ORDER BY lower(name),id;
-- name: Profile :one
SELECT id,username,name,email,role,can_wfh,active,device_required,user_code,phone,address,description,started_work_at,profile_picture,supervisor_id FROM users WHERE id=$1;
-- name: SupervisorName :one
SELECT s.name FROM users u JOIN users s ON s.id=u.supervisor_id WHERE u.id=$1;
-- name: UpdateUser :execrows
UPDATE users SET name=$2,email=$3,role=$4,can_wfh=$5,active=$6,device_required=$7,user_code=$8,phone=$9,address=$10,description=$11,started_work_at=$12,profile_picture=$13,supervisor_id=$14 WHERE id=$1;
-- name: BindDevice :exec
UPDATE users SET device_id=sqlc.arg(device)::text WHERE id=$1;
-- name: ResetDevice :execrows
UPDATE users SET device_id=NULL WHERE id=$1;
-- name: ChangePassword :execrows
UPDATE users SET password_hash=$2 WHERE id=$1;
-- name: LockHash :one
SELECT password_hash FROM users WHERE id=$1 FOR UPDATE;
-- name: ResetRecipient :one
SELECT id,email FROM users WHERE email=$1 AND active FOR UPDATE;
-- name: IssueReset :execrows
INSERT INTO password_resets(user_id,digest,expires_at) VALUES ($1,$2,now()+interval '15 minutes')
ON CONFLICT(user_id) DO UPDATE SET digest=excluded.digest,expires_at=excluded.expires_at
WHERE password_resets.expires_at < now()+interval '14 minutes';
-- name: FindReset :one
SELECT user_id FROM password_resets WHERE digest=$1 AND expires_at>now();
-- name: ConsumeReset :execrows
DELETE FROM password_resets WHERE digest=$1 AND expires_at>now();
-- name: RevokeReset :exec
DELETE FROM password_resets WHERE user_id=$1;

-- name: IsProfileImage :one
SELECT EXISTS(SELECT 1 FROM uploads WHERE id=$1 AND media_type IN ('image/jpeg','image/png'));

-- name: SupervisorAllowed :one
WITH RECURSIVE up(id, depth) AS (
 SELECT u.id, 1 FROM users u WHERE u.id=sqlc.arg(supervisor)::bigint AND u.active
 UNION ALL
 SELECT u.supervisor_id, up.depth+1 FROM up JOIN users u ON u.id=up.id WHERE u.supervisor_id IS NOT NULL AND up.depth<32
)
SELECT EXISTS(SELECT 1 FROM up) AND NOT EXISTS(SELECT 1 FROM up WHERE id=sqlc.arg(user_id)::bigint)::bool AS allowed;
-- name: SetSupervisorByUsername :exec
UPDATE users u SET supervisor_id=s.id FROM users s WHERE u.username=sqlc.arg(username) AND s.username=sqlc.arg(supervisor) AND u.supervisor_id IS NULL;
-- name: LockHierarchy :exec
SELECT pg_advisory_xact_lock(7243001);
