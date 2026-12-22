-- name: RegisterUpload :exec
INSERT INTO uploads(id, owner_id, media_type, size_bytes) VALUES ($1,$2,$3,$4);
-- name: VisibleUpload :one
SELECT u.* FROM uploads u WHERE u.id=sqlc.arg(id) AND (
 u.owner_id=sqlc.arg(owner_id) OR sqlc.arg(staff)::boolean OR EXISTS
 (SELECT 1 FROM users a WHERE a.id=sqlc.arg(owner_id) AND a.profile_picture=u.id));
-- name: SaveReport :one
INSERT INTO reports(title,start_date,end_date,generated_by,details) VALUES ($1,$2,$3,$4,$5) RETURNING id;
-- name: ListReports :many
SELECT r.id,r.title,r.start_date,r.end_date,r.generated_at,r.generated_by,u.name AS generated_by_name FROM reports r JOIN users u ON u.id=r.generated_by
WHERE (sqlc.narg(q)::text IS NULL OR r.title ILIKE sqlc.narg(q)) AND (sqlc.narg(year)::int IS NULL OR extract(year FROM r.start_date)=sqlc.narg(year) OR extract(year FROM r.end_date)=sqlc.narg(year))
 AND (sqlc.narg(start_date)::date IS NULL OR r.start_date=sqlc.narg(start_date)) AND (sqlc.narg(end_date)::date IS NULL OR r.end_date=sqlc.narg(end_date))
ORDER BY r.id DESC LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);
-- name: CountReports :one
SELECT count(*) FROM reports r
WHERE (sqlc.narg(q)::text IS NULL OR r.title ILIKE sqlc.narg(q)) AND (sqlc.narg(year)::int IS NULL OR extract(year FROM r.start_date)=sqlc.narg(year) OR extract(year FROM r.end_date)=sqlc.narg(year))
 AND (sqlc.narg(start_date)::date IS NULL OR r.start_date=sqlc.narg(start_date)) AND (sqlc.narg(end_date)::date IS NULL OR r.end_date=sqlc.narg(end_date));
-- name: ReadReport :one
SELECT * FROM reports WHERE id=$1;
-- name: Recap :many
WITH dates AS (
 SELECT generate_series(sqlc.arg(start_date)::date::timestamp,sqlc.arg(end_date)::date::timestamp,'1 day')::date AS day
)
SELECT u.id AS user_id,u.name,d.day::date AS work_date,coalesce(a.mode,'')::text AS mode,
 a.check_in,a.check_out,coalesce(a.late_minutes,0)::integer AS late_minutes,
 (extract(isodow FROM d.day) <= 5 AND h.work_date IS NULL)::boolean AS workday,
 (coalesce(a.check_out-a.check_in >= make_interval(mins => a.required_minutes), false))::boolean AS full_time,
 coalesce(s.cut_leave,false)::boolean AS annual_leave,
 coalesce(at.name,'')::text AS absence,ot.overtime_start,ot.overtime_end
FROM users u CROSS JOIN dates d
LEFT JOIN office_holidays h ON h.work_date=d.day
LEFT JOIN attendance a ON a.user_id=u.id AND a.work_date=d.day
LEFT JOIN submissions s ON s.user_id=u.id AND s.work_date=d.day AND s.kind='absence' AND s.status='approved'
LEFT JOIN absence_types at ON at.id=s.absence_type_id
LEFT JOIN submissions ot ON ot.user_id=u.id AND ot.work_date=d.day AND ot.kind='overtime' AND ot.status='approved'
WHERE (sqlc.arg(user_filter)::bigint=0 OR u.id=sqlc.arg(user_filter)) AND u.role='karyawan'
 AND (u.active OR a.user_id IS NOT NULL OR s.id IS NOT NULL OR ot.id IS NOT NULL)
 AND (u.started_work_at IS NULL OR u.started_work_at<=d.day)
ORDER BY u.id,d.day;
-- name: OfficeCutoff :one
SELECT cutoff_day FROM office_config WHERE id=1;
