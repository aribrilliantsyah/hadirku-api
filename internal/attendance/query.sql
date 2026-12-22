-- name: SeedOffice :exec
INSERT INTO office_config(id,name,latitude,longitude,radius_m,annual_leave,cutoff_day,start_time,end_time) VALUES(1,'Kantor Demo',0,0,50,12,25,'08:00','17:00') ON CONFLICT(id) DO NOTHING;
-- name: SeedTypes :exec
INSERT INTO absence_types(seed_key,name,cut_annual_leave) VALUES('sick','Sakit',false),('annual','Cuti Tahunan',true),('family','Acara Keluarga',false) ON CONFLICT(seed_key) DO NOTHING;
-- name: Office :one
SELECT * FROM office_config WHERE id=1;
-- name: SetOffice :one
UPDATE office_config SET name=$1,latitude=$2,longitude=$3,radius_m=$4,annual_leave=$5,cutoff_day=$6,start_time=sqlc.arg(starts)::text::time,end_time=sqlc.arg(ends)::text::time WHERE id=1 RETURNING *;
-- name: Types :many
SELECT * FROM absence_types WHERE active OR sqlc.arg(include_inactive)::bool ORDER BY id;
-- name: CreateType :one
INSERT INTO absence_types(name,cut_annual_leave) VALUES($1,$2) RETURNING *;
-- name: UpdateType :one
UPDATE absence_types SET name=$2,cut_annual_leave=$3,active=$4 WHERE id=$1 RETURNING *;
-- name: LockUser :one
SELECT can_wfh FROM users WHERE id=$1 AND active FOR UPDATE;
-- name: CheckIn :one
INSERT INTO attendance(user_id,work_date,mode,latitude,longitude,late_minutes,required_minutes)
SELECT $1,(now() AT TIME ZONE 'Asia/Jakarta')::date,$2,$3,$4,
 greatest(0,ceil(extract(epoch FROM ((now() AT TIME ZONE 'Asia/Jakarta')::time-start_time))/60))::int,
 (extract(epoch FROM (end_time-start_time))/60)::int FROM office_config WHERE id=1
 AND NOT EXISTS(SELECT 1 FROM submissions s WHERE s.user_id=$1 AND s.work_date=(now() AT TIME ZONE 'Asia/Jakarta')::date AND s.kind='absence' AND s.status='approved')
RETURNING *;
-- name: Today :one
SELECT * FROM attendance WHERE user_id=$1 AND work_date=(now() AT TIME ZONE 'Asia/Jakarta')::date;
-- name: CheckOut :one
UPDATE attendance SET check_out=now(),checkout_latitude=sqlc.arg(lat)::float8,checkout_longitude=sqlc.arg(lon)::float8 WHERE user_id=$1 AND work_date=(now() AT TIME ZONE 'Asia/Jakarta')::date AND check_out IS NULL RETURNING *;
-- name: History :many
SELECT * FROM attendance WHERE user_id=sqlc.arg(user_id)
 AND (sqlc.narg(from_date)::date IS NULL OR work_date>=sqlc.narg(from_date)) AND (sqlc.narg(to_date)::date IS NULL OR work_date<=sqlc.narg(to_date))
 AND (sqlc.narg(mode)::text IS NULL OR mode=sqlc.narg(mode))
ORDER BY CASE WHEN sqlc.arg(sort)::text='oldest' THEN work_date END, work_date DESC LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);
-- name: HistoryCount :one
SELECT count(*) FROM attendance WHERE user_id=sqlc.arg(user_id)
 AND (sqlc.narg(from_date)::date IS NULL OR work_date>=sqlc.narg(from_date)) AND (sqlc.narg(to_date)::date IS NULL OR work_date<=sqlc.narg(to_date))
 AND (sqlc.narg(mode)::text IS NULL OR mode=sqlc.narg(mode));
-- name: Submit :one
INSERT INTO submissions(user_id,submitted_by,kind,work_date,reason,attachment,absence_type_id,cut_leave)
SELECT sqlc.arg(uid),sqlc.arg(submitter),sqlc.arg(kind),sqlc.arg(day)::text::date,sqlc.arg(reason),sqlc.arg(attachment),t.id,coalesce(t.cut_annual_leave,false)
FROM (SELECT 1) x LEFT JOIN absence_types t ON t.id=sqlc.arg(type_id)::bigint AND t.active
WHERE (sqlc.arg(kind)::text='overtime' OR t.id IS NOT NULL) RETURNING *;
-- Scope "mine" is the person's own requests, "filed" what they filed for others,
-- "all" everything visible to them (their own and filed, or every request for HRD and admin).
-- name: Requests :many
SELECT s.*,u.name AS user_name,b.name AS submitted_by_name,t.name AS absence_type_name FROM submissions s JOIN users u ON u.id=s.user_id JOIN users b ON b.id=s.submitted_by LEFT JOIN absence_types t ON t.id=s.absence_type_id
WHERE CASE sqlc.arg(scope)::text WHEN 'mine' THEN s.user_id=sqlc.arg(viewer) WHEN 'filed' THEN s.submitted_by=sqlc.arg(viewer) AND s.user_id<>sqlc.arg(viewer)
  ELSE s.user_id=sqlc.arg(viewer) OR s.submitted_by=sqlc.arg(viewer) OR sqlc.arg(all_users)::bool END
 AND (sqlc.narg(kind)::text IS NULL OR s.kind=sqlc.narg(kind)) AND (sqlc.narg(status)::text IS NULL OR s.status=sqlc.narg(status))
 AND (sqlc.narg(from_date)::date IS NULL OR s.work_date>=sqlc.narg(from_date)) AND (sqlc.narg(to_date)::date IS NULL OR s.work_date<=sqlc.narg(to_date))
 AND (sqlc.narg(person)::bigint IS NULL OR s.user_id=sqlc.narg(person))
 AND (sqlc.narg(q)::text IS NULL OR u.name ILIKE sqlc.narg(q) OR s.reason ILIKE sqlc.narg(q) OR t.name ILIKE sqlc.narg(q))
ORDER BY CASE WHEN sqlc.arg(sort)::text='work_date' THEN s.work_date END DESC, CASE WHEN sqlc.arg(sort)::text='oldest' THEN s.id END, s.id DESC
LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);
-- name: RequestsCount :one
SELECT count(*) FROM submissions s JOIN users u ON u.id=s.user_id LEFT JOIN absence_types t ON t.id=s.absence_type_id
WHERE CASE sqlc.arg(scope)::text WHEN 'mine' THEN s.user_id=sqlc.arg(viewer) WHEN 'filed' THEN s.submitted_by=sqlc.arg(viewer) AND s.user_id<>sqlc.arg(viewer)
  ELSE s.user_id=sqlc.arg(viewer) OR s.submitted_by=sqlc.arg(viewer) OR sqlc.arg(all_users)::bool END
 AND (sqlc.narg(kind)::text IS NULL OR s.kind=sqlc.narg(kind)) AND (sqlc.narg(status)::text IS NULL OR s.status=sqlc.narg(status))
 AND (sqlc.narg(from_date)::date IS NULL OR s.work_date>=sqlc.narg(from_date)) AND (sqlc.narg(to_date)::date IS NULL OR s.work_date<=sqlc.narg(to_date))
 AND (sqlc.narg(person)::bigint IS NULL OR s.user_id=sqlc.narg(person))
 AND (sqlc.narg(q)::text IS NULL OR u.name ILIKE sqlc.narg(q) OR s.reason ILIKE sqlc.narg(q) OR t.name ILIKE sqlc.narg(q));
-- name: GetSubmission :one
SELECT * FROM submissions WHERE id=$1;
-- name: GetRequest :one
SELECT * FROM submissions WHERE id=$1 FOR UPDATE;
-- name: Balance :one
SELECT greatest(0, annual_leave-(SELECT count(*) FROM submissions WHERE user_id=$1 AND status='approved' AND cut_leave AND extract(year FROM work_date)=sqlc.arg(year)::int))::int AS remaining FROM office_config WHERE id=1;
-- name: HasAttendance :one
SELECT EXISTS(SELECT 1 FROM attendance WHERE user_id=$1 AND work_date=$2)::bool;
-- name: Decide :one
UPDATE submissions SET status=$2,reviewed_by=sqlc.arg(actor)::bigint,reviewed_at=now() WHERE id=$1 AND status='pending' RETURNING *;
-- name: StartOvertime :one
UPDATE submissions s SET overtime_start=now() WHERE s.user_id=$1 AND s.kind='overtime' AND s.work_date=(now() AT TIME ZONE 'Asia/Jakarta')::date AND s.status='approved' AND s.overtime_start IS NULL
AND (EXISTS(SELECT 1 FROM attendance a WHERE a.user_id=s.user_id AND a.work_date=s.work_date AND a.check_out IS NOT NULL)
 OR ((extract(isodow FROM now() AT TIME ZONE 'Asia/Jakarta') IN (6,7) OR EXISTS(SELECT 1 FROM office_holidays h WHERE h.work_date=s.work_date)) AND NOT EXISTS(SELECT 1 FROM attendance a WHERE a.user_id=s.user_id AND a.work_date=s.work_date))) RETURNING s.*;
-- name: EndOvertime :one
UPDATE submissions SET overtime_end=now() WHERE id=$1 AND user_id=$2 AND kind='overtime' AND overtime_start IS NOT NULL AND overtime_end IS NULL RETURNING *;

-- name: SetHoliday :one
INSERT INTO office_holidays(work_date,name) VALUES(sqlc.arg(day)::text::date,sqlc.arg(name)) ON CONFLICT(work_date) DO UPDATE SET name=excluded.name RETURNING *;
-- name: Holidays :many
SELECT * FROM office_holidays WHERE (sqlc.narg(year)::int IS NULL OR extract(year FROM work_date)=sqlc.narg(year))
 AND (sqlc.narg(q)::text IS NULL OR name ILIKE sqlc.narg(q))
ORDER BY CASE WHEN sqlc.arg(sort)::text='newest' THEN work_date END DESC, work_date LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);
-- name: HolidaysCount :one
SELECT count(*) FROM office_holidays WHERE (sqlc.narg(year)::int IS NULL OR extract(year FROM work_date)=sqlc.narg(year))
 AND (sqlc.narg(q)::text IS NULL OR name ILIKE sqlc.narg(q));
-- name: DeleteHoliday :execrows
DELETE FROM office_holidays WHERE work_date=sqlc.arg(day)::text::date;
-- Status per person on a day: missing (no check-in, no approved absence), late, present (on time), leave.
-- name: Monitor :many
WITH day AS (
 SELECT u.id AS user_id,u.name,a.check_in,a.check_out,a.mode,t.name AS absence,coalesce(a.late_minutes,0)::int AS late_minutes,sv.name AS supervisor_name,
  CASE WHEN t.name IS NOT NULL THEN 'leave' WHEN a.check_in IS NULL THEN 'missing' WHEN a.late_minutes>0 THEN 'late' ELSE 'present' END::text AS state
 FROM users u LEFT JOIN users sv ON sv.id=u.supervisor_id LEFT JOIN attendance a ON a.user_id=u.id AND a.work_date=sqlc.arg(day)::text::date
 LEFT JOIN submissions s ON s.user_id=u.id AND s.work_date=sqlc.arg(day)::text::date AND s.kind='absence' AND s.status='approved'
 LEFT JOIN absence_types t ON t.id=s.absence_type_id
 WHERE u.active AND u.role='karyawan' AND (sqlc.narg(q)::text IS NULL OR u.name ILIKE sqlc.narg(q) OR sv.name ILIKE sqlc.narg(q))
)
SELECT * FROM day WHERE sqlc.narg(state)::text IS NULL OR state=sqlc.narg(state) OR (sqlc.narg(state)='attended' AND state IN ('present','late'))
ORDER BY CASE WHEN sqlc.arg(sort)::text='followup' THEN array_position(ARRAY['missing','late','leave','present'],state) END,
 CASE WHEN sqlc.arg(sort)::text='check_in' THEN check_in END, CASE WHEN sqlc.arg(sort)::text='late' THEN late_minutes END DESC, lower(name), user_id
LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);
-- Counts for every state, under the same search, so filter chips show real numbers.
-- name: MonitorCounts :one
WITH day AS (
 SELECT CASE WHEN t.name IS NOT NULL THEN 'leave' WHEN a.check_in IS NULL THEN 'missing' WHEN a.late_minutes>0 THEN 'late' ELSE 'present' END AS state
 FROM users u LEFT JOIN users sv ON sv.id=u.supervisor_id LEFT JOIN attendance a ON a.user_id=u.id AND a.work_date=sqlc.arg(day)::text::date
 LEFT JOIN submissions s ON s.user_id=u.id AND s.work_date=sqlc.arg(day)::text::date AND s.kind='absence' AND s.status='approved'
 LEFT JOIN absence_types t ON t.id=s.absence_type_id
 WHERE u.active AND u.role='karyawan' AND (sqlc.narg(q)::text IS NULL OR u.name ILIKE sqlc.narg(q) OR sv.name ILIKE sqlc.narg(q))
)
SELECT count(*) AS everyone,count(*) FILTER(WHERE state='missing') AS missing,count(*) FILTER(WHERE state='late') AS late,
 count(*) FILTER(WHERE state='present') AS present,count(*) FILTER(WHERE state='leave') AS leave FROM day;
-- name: EmployeeBalances :many
SELECT u.id AS user_id,u.name,greatest(0,o.annual_leave-count(s.id))::int AS remaining
FROM users u CROSS JOIN office_config o LEFT JOIN submissions s ON s.user_id=u.id AND s.status='approved' AND s.cut_leave AND extract(year FROM s.work_date)=sqlc.arg(year)::int
WHERE u.active AND u.role='karyawan' AND (sqlc.narg(q)::text IS NULL OR u.name ILIKE sqlc.narg(q)) GROUP BY u.id,o.annual_leave
ORDER BY CASE WHEN sqlc.arg(sort)::text='remaining' THEN greatest(0,o.annual_leave-count(s.id)) END, lower(u.name), u.id
LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);
-- name: EmployeeBalancesCount :one
SELECT count(*) FROM users u WHERE u.active AND u.role='karyawan' AND (sqlc.narg(q)::text IS NULL OR u.name ILIKE sqlc.narg(q));
-- name: Dashboard :one
SELECT count(*) FILTER(WHERE kind='absence') AS absence_days,count(*) FILTER(WHERE kind='overtime') AS overtime_days
FROM submissions WHERE user_id=$1 AND status='approved' AND extract(year FROM work_date)=sqlc.arg(year)::int;
-- name: TodayRequests :many
SELECT * FROM submissions WHERE user_id=$1 AND work_date=(now() AT TIME ZONE 'Asia/Jakarta')::date ORDER BY id;

-- name: SupervisorChain :many
WITH RECURSIVE chain(id, depth) AS (
 SELECT u.supervisor_id, 1 FROM users u WHERE u.id=$1 AND u.supervisor_id IS NOT NULL
 UNION ALL
 SELECT u.supervisor_id, c.depth+1 FROM chain c JOIN users u ON u.id=c.id WHERE u.supervisor_id IS NOT NULL AND c.depth<32
)
SELECT c.id::bigint AS id,u.role FROM chain c JOIN users u ON u.id=c.id WHERE u.active ORDER BY c.depth;
-- name: Supervisor :one
SELECT supervisor_id FROM users WHERE id=$1 AND active;
-- name: HasReports :one
SELECT EXISTS(SELECT 1 FROM users WHERE supervisor_id=$1 AND active)::bool;
-- name: Team :many
WITH team AS (
 SELECT u.id,u.username,u.name,u.role,a.check_in,a.check_out,coalesce(a.late_minutes,0)::int AS late_minutes,t.name AS absence,
  (SELECT count(*) FROM users r WHERE r.supervisor_id=u.id AND r.active)::int AS reports,
  CASE WHEN t.name IS NOT NULL THEN 'leave' WHEN a.check_in IS NULL THEN 'missing' WHEN a.late_minutes>0 THEN 'late' ELSE 'present' END::text AS state
 FROM users u
 LEFT JOIN attendance a ON a.user_id=u.id AND a.work_date=(now() AT TIME ZONE 'Asia/Jakarta')::date
 LEFT JOIN submissions s ON s.user_id=u.id AND s.work_date=(now() AT TIME ZONE 'Asia/Jakarta')::date AND s.kind='absence' AND s.status='approved'
 LEFT JOIN absence_types t ON t.id=s.absence_type_id
 WHERE u.supervisor_id=sqlc.arg(lead) AND u.active AND (sqlc.narg(q)::text IS NULL OR u.name ILIKE sqlc.narg(q) OR u.username ILIKE sqlc.narg(q))
)
SELECT * FROM team WHERE sqlc.narg(state)::text IS NULL OR state=sqlc.narg(state) OR (sqlc.narg(state)='attended' AND state IN ('present','late'))
ORDER BY CASE WHEN sqlc.arg(sort)::text='followup' THEN array_position(ARRAY['missing','late','leave','present'],state) END, lower(name), id
LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);
-- name: TeamCounts :one
WITH team AS (
 SELECT CASE WHEN t.name IS NOT NULL THEN 'leave' WHEN a.check_in IS NULL THEN 'missing' WHEN a.late_minutes>0 THEN 'late' ELSE 'present' END AS state
 FROM users u
 LEFT JOIN attendance a ON a.user_id=u.id AND a.work_date=(now() AT TIME ZONE 'Asia/Jakarta')::date
 LEFT JOIN submissions s ON s.user_id=u.id AND s.work_date=(now() AT TIME ZONE 'Asia/Jakarta')::date AND s.kind='absence' AND s.status='approved'
 LEFT JOIN absence_types t ON t.id=s.absence_type_id
 WHERE u.supervisor_id=sqlc.arg(lead) AND u.active AND (sqlc.narg(q)::text IS NULL OR u.name ILIKE sqlc.narg(q) OR u.username ILIKE sqlc.narg(q))
)
SELECT count(*) AS everyone,count(*) FILTER(WHERE state='missing') AS missing,count(*) FILTER(WHERE state='late') AS late,
 count(*) FILTER(WHERE state='present') AS present,count(*) FILTER(WHERE state='leave') AS leave FROM team;
-- name: AddApproval :exec
INSERT INTO submission_approvals(submission_id,step,stage,approver_id) VALUES($1,$2,$3,$4);
-- name: CurrentApproval :one
SELECT * FROM submission_approvals WHERE submission_id=$1 AND status='pending' ORDER BY step LIMIT 1 FOR UPDATE;
-- name: DecideApproval :exec
UPDATE submission_approvals SET status=sqlc.arg(status),decided_by=sqlc.arg(actor)::bigint,decided_at=now() WHERE submission_id=$1 AND step=$2 AND status='pending';
-- name: Approvals :many
SELECT * FROM submission_approvals WHERE submission_id=$1 ORDER BY step;
-- name: ApprovalSteps :many
SELECT a.*,p.name AS approver_name,d.name AS decided_by_name FROM submission_approvals a
LEFT JOIN users p ON p.id=a.approver_id LEFT JOIN users d ON d.id=a.decided_by
WHERE a.submission_id=$1 ORDER BY a.step;
-- name: PendingApprovals :many
SELECT s.*,a.step,a.stage,u.name AS user_name,b.name AS submitted_by_name,t.name AS absence_type_name FROM submissions s JOIN LATERAL (
 SELECT step,stage,approver_id FROM submission_approvals WHERE submission_id=s.id AND status='pending' ORDER BY step LIMIT 1
) a ON true JOIN users u ON u.id=s.user_id JOIN users b ON b.id=s.submitted_by LEFT JOIN absence_types t ON t.id=s.absence_type_id
WHERE s.status='pending' AND (a.approver_id=sqlc.arg(uid)::bigint OR (a.stage='hrd' AND sqlc.arg(manager)::bool AND EXISTS(SELECT 1 FROM users m WHERE m.id=sqlc.arg(uid)::bigint AND m.supervisor_id IS NULL)))
 AND (sqlc.narg(kind)::text IS NULL OR s.kind=sqlc.narg(kind))
 AND (sqlc.narg(q)::text IS NULL OR u.name ILIKE sqlc.narg(q) OR b.name ILIKE sqlc.narg(q) OR s.reason ILIKE sqlc.narg(q) OR t.name ILIKE sqlc.narg(q))
ORDER BY CASE WHEN sqlc.arg(sort)::text='work_date' THEN s.work_date END, CASE WHEN sqlc.arg(sort)::text='newest' THEN s.created_at END DESC, s.created_at, s.id
LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);
-- name: PendingApprovalsCount :one
SELECT count(*) FROM submissions s JOIN LATERAL (
 SELECT stage,approver_id FROM submission_approvals WHERE submission_id=s.id AND status='pending' ORDER BY step LIMIT 1
) a ON true JOIN users u ON u.id=s.user_id JOIN users b ON b.id=s.submitted_by LEFT JOIN absence_types t ON t.id=s.absence_type_id
WHERE s.status='pending' AND (a.approver_id=sqlc.arg(uid)::bigint OR (a.stage='hrd' AND sqlc.arg(manager)::bool AND EXISTS(SELECT 1 FROM users m WHERE m.id=sqlc.arg(uid)::bigint AND m.supervisor_id IS NULL)))
 AND (sqlc.narg(kind)::text IS NULL OR s.kind=sqlc.narg(kind))
 AND (sqlc.narg(q)::text IS NULL OR u.name ILIKE sqlc.narg(q) OR b.name ILIKE sqlc.narg(q) OR s.reason ILIKE sqlc.narg(q) OR t.name ILIKE sqlc.narg(q));
-- name: DecidedApprovals :many
SELECT s.*,a.step,a.stage,a.status AS decision,a.decided_at,u.name AS user_name,b.name AS submitted_by_name,t.name AS absence_type_name
FROM submission_approvals a JOIN submissions s ON s.id=a.submission_id JOIN users u ON u.id=s.user_id JOIN users b ON b.id=s.submitted_by LEFT JOIN absence_types t ON t.id=s.absence_type_id
WHERE a.decided_by=sqlc.arg(uid) AND (sqlc.narg(kind)::text IS NULL OR s.kind=sqlc.narg(kind)) AND (sqlc.narg(decision)::text IS NULL OR a.status=sqlc.narg(decision))
 AND (sqlc.narg(q)::text IS NULL OR u.name ILIKE sqlc.narg(q) OR b.name ILIKE sqlc.narg(q) OR s.reason ILIKE sqlc.narg(q) OR t.name ILIKE sqlc.narg(q))
ORDER BY a.decided_at DESC, s.id DESC LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);
-- name: DecidedApprovalsCount :one
SELECT count(*) FROM submission_approvals a JOIN submissions s ON s.id=a.submission_id JOIN users u ON u.id=s.user_id JOIN users b ON b.id=s.submitted_by LEFT JOIN absence_types t ON t.id=s.absence_type_id
WHERE a.decided_by=sqlc.arg(uid) AND (sqlc.narg(kind)::text IS NULL OR s.kind=sqlc.narg(kind)) AND (sqlc.narg(decision)::text IS NULL OR a.status=sqlc.narg(decision))
 AND (sqlc.narg(q)::text IS NULL OR u.name ILIKE sqlc.narg(q) OR b.name ILIKE sqlc.narg(q) OR s.reason ILIKE sqlc.narg(q) OR t.name ILIKE sqlc.narg(q));
