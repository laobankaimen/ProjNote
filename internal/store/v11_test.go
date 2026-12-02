package store

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func TestV11ProjectPeriodsLedgerAndSharedMembers(t *testing.T) {
	s := testStore(t)
	member, err := s.CreateLANMember(map[string]any{"name": "王工"})
	if err != nil {
		t.Fatal(err)
	}
	p := mustCreate(t, s, "projects", map[string]any{"name": "周期项目", "member_ids": []any{member["id"]}})
	q := mustCreate(t, s, "projects", map[string]any{"name": "另一个项目", "member_ids": []any{member["id"]}})
	for _, pid := range []any{p["id"], q["id"]} {
		page, e := s.ProjectMembers(text(pid), nil)
		if e != nil || page["total"] != 1 || mapItems(page["items"])[0]["id"] != member["id"] {
			t.Fatal(page, e)
		}
	}
	bad, err := s.Create("projects", map[string]any{"name": "不能半创建", "member_ids": []any{"missing"}})
	if err == nil || bad != nil {
		t.Fatal("bad initial roster not atomic", bad, err)
	}
	one := mustCreate(t, s, "team_daily_entries", map[string]any{"project_id": p["id"], "log_date": "2026-12-01", "member_id": member["id"], "person_name": "忽略输入", "content": "星期二完成联调"})
	mustCreate(t, s, "team_daily_entries", map[string]any{"project_id": p["id"], "log_date": "2026-12-02", "member_id": member["id"], "content": "星期三整理文档"})
	week := mustCreate(t, s, "team_daily_entries", map[string]any{"project_id": p["id"], "period_type": "week", "log_date": "2026-12-02", "member_id": member["id"], "content": "本周汇报"})
	if week["log_date"] != "2026-11-30" || one["person_name"] != "王工" {
		t.Fatal(week, one)
	}
	mustCreate(t, s, "team_daily_entries", map[string]any{"project_id": q["id"], "log_date": "2026-12-01", "member_id": member["id"], "content": "其他项目不应混入"})
	for _, spec := range []struct{ period, date, start, include, exclude string }{{"day", "2026-12-01", "2026-12-01", "星期二完成联调", "星期三整理文档"}, {"week", "2026-12-02", "2026-11-30", "星期三整理文档", "其他项目不应混入"}, {"month", "2026-12-15", "2026-12-01", "星期三整理文档", "本周汇报"}} {
		draft, e := s.ProjectPeriodLog(text(p["id"]), spec.date, spec.period)
		if e != nil {
			t.Fatal(e)
		}
		if draft["log_date"] != spec.start || !strings.Contains(text(draft["content"]), spec.include) || strings.Contains(text(draft["content"]), spec.exclude) {
			t.Fatal(draft)
		}
		log, e := s.SaveProjectDailyLog(draft)
		if e != nil {
			t.Fatal(e)
		}
		if periodOf(log) != spec.period {
			t.Fatal(log)
		}
		if _, e = s.SaveProjectDailyLog(draft); e == nil {
			t.Fatal("duplicate scope accepted")
		}
		export, e := s.ExportSnapshot("project_daily_logs", text(log["id"]))
		if e != nil || export["period_type"] != spec.period {
			t.Fatal(export, e)
		}
	}
	filters := map[string]string{"date_from": "2026-12-01", "date_to": "2026-12-31", "scope": "people", "member_id": text(member["id"])}
	page, e := s.WorkLedger(text(p["id"]), filters, false)
	if e != nil || page["total"] != 3 {
		t.Fatal(page, e)
	}
	filters["period_type"] = "week"
	page, e = s.WorkLedger(text(p["id"]), filters, true)
	if e != nil || page["total"] != 1 {
		t.Fatal(page, e)
	}
	filters["member_id"] = "other"
	page, e = s.WorkLedger(text(p["id"]), filters, true)
	if e != nil || page["total"] != 0 {
		t.Fatal(page, e)
	}
	delete(filters, "member_id")
	delete(filters, "period_type")
	filters["scope"] = "project"
	page, e = s.WorkLedger(text(p["id"]), filters, true)
	if e != nil || page["total"] != 3 {
		t.Fatal(page, e)
	}
	assertChain(t, s)
}
func TestV11MigrationKeepsV10SnapshotsAndLateFailureRollsBack(t *testing.T) {
	root := t.TempDir()
	db := legacyV8(t, root)
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	if e = migrateV9(tx); e != nil {
		t.Fatal(e)
	}
	if e = migrateV10(tx); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	old := &Store{DB: db}
	p := mustCreate(t, old, "projects", map[string]any{"name": "升级前日报"})
	draft, e := old.ProjectDailyLog(text(p["id"]), "2026-11-02")
	if e != nil {
		t.Fatal(e)
	}
	// Use generic create: the canonical saver now queries the v11 period index.
	log := mustCreate(t, old, "project_daily_logs", draft)
	snapshot := text(log["content"])
	if _, e = db.Exec("CREATE TABLE attachment_gc(collision TEXT)"); e != nil {
		t.Fatal(e)
	}
	db.Close()
	if partial, e := Open(root); e == nil {
		partial.Close()
		t.Fatal("late collision accepted")
	}
	db, e = sql.Open("sqlite", filepath.Join(root, "app.db"))
	if e != nil {
		t.Fatal(e)
	}
	var version, added int
	db.QueryRow("PRAGMA user_version").Scan(&version)
	db.QueryRow("SELECT count(*) FROM pragma_table_info('project_daily_logs')WHERE name='period_type'").Scan(&added)
	if version != 10 || added != 0 {
		t.Fatal("partial upgrade", version, added)
	}
	db.Exec("DROP TABLE attachment_gc")
	db.Close()
	s, e := Open(root)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	s.DB.QueryRow("PRAGMA user_version").Scan(&version)
	if version != 11 {
		t.Fatal(version)
	}
	got, e := s.GetProjectDailyLog(text(log["id"]))
	if e != nil || got["period_type"] != "day" || text(got["content"]) != snapshot || got["version"] != log["version"] {
		t.Fatal("old report changed", got, e)
	}
}
func TestPurgeTrashRequiresConfirmVersionAndReleasesLinksAtomically(t *testing.T) {
	s := testStore(t)
	p := mustCreate(t, s, "projects", map[string]any{"name": "永久删除"})
	r := mustCreate(t, s, "records", map[string]any{"project_id": p["id"], "content": "要删除"})
	if _, e := s.PurgeTrash("records", text(r["id"]), map[string]any{"version": r["version"], "confirmation": "永久删除"}); e == nil {
		t.Fatal("active record purged")
	}
	trashed, e := s.SoftDelete("records", text(r["id"]), map[string]any{"version": r["version"]})
	if e != nil {
		t.Fatal(e)
	}
	v := mapItems(trashed["items"])[0]["version"]
	if _, e = s.PurgeTrash("records", text(r["id"]), map[string]any{"version": v}); e == nil {
		t.Fatal("unconfirmed purge accepted")
	}
	if _, e = s.PurgeTrash("records", text(r["id"]), map[string]any{"version": 1, "confirmation": "永久删除"}); e == nil {
		t.Fatal("stale purge accepted")
	}
	if _, e = s.PurgeTrash("records", text(r["id"]), map[string]any{"version": v, "confirmation": "永久删除"}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.RestoreTrash("records", text(r["id"]), map[string]any{"version": v}); e == nil {
		t.Fatal("purged record restored")
	}
	requirement := mustCreate(t, s, "requirements", requirementInput(p["id"]))
	_, e = s.SoftDelete("requirements", text(requirement["id"]), map[string]any{"version": requirement["version"]})
	if e != nil {
		t.Fatal(e)
	}
	trash, _ := getIncludingTrash(s.DB, "requirements", text(requirement["id"]), true)
	if _, e = s.PurgeTrash("requirements", text(requirement["id"]), map[string]any{"version": trash["version"], "confirmation": "永久删除"}); e != nil {
		t.Fatal(e)
	}
	var grants int
	s.DB.QueryRow("SELECT count(*) FROM purge_permissions").Scan(&grants)
	if grants != 0 {
		t.Fatal("purge privilege leaked")
	}
	assertChain(t, s)
}

func TestV11WeeklyLANIncludesEveryDayAndFrozenSourceConflicts(t *testing.T) {
	s := testStore(t)
	p := mustCreate(t, s, "projects", map[string]any{"name": "每日日报均需纳入"})
	m := mustLANMember(t, s, "成员", []any{p["id"]}, nil)
	a := mustLANEntry(t, s, m["id"], lanEntryInput(p["id"], "2026-12-01", "周二产出", 60))
	mustLANEntry(t, s, m["id"], lanEntryInput(p["id"], "2026-12-02", "周三产出", 90))
	draft, e := s.ProjectPeriodLog(text(p["id"]), "2026-12-02", "week")
	if e != nil {
		t.Fatal(e)
	}
	snap := draft["source_snapshot"].(map[string]any)
	if num(snap["total_minutes"]) != 150 || len(mapItems(snap["lan_entries"])) != 2 || !strings.Contains(text(draft["content"]), "周二产出") || !strings.Contains(text(draft["content"]), "周三产出") {
		t.Fatal(draft)
	}
	saved, e := s.SaveProjectDailyLog(draft)
	if e != nil {
		t.Fatal(e)
	}
	_, e = s.SaveLANDailyEntry(text(m["id"]), map[string]any{"id": a["id"], "version": a["version"], "project_id": p["id"], "work_date": "2026-12-01", "content": "新产出", "minutes": 30})
	if e != nil {
		t.Fatal(e)
	}
	draft["save_as_new"] = true
	draft["title"] = "来源已失效"
	if _, e = s.SaveProjectDailyLog(draft); e == nil {
		t.Fatal("stale weekly snapshot accepted")
	}
	if _, e = s.Update("project_daily_logs", text(saved["id"]), map[string]any{"version": saved["version"], "content": "仅修改已保存正文"}); e != nil {
		t.Fatal(e)
	}
	ledger, e := s.WorkLedger(text(p["id"]), map[string]string{"date_from": "2026-12-01", "date_to": "2026-12-31", "member_id": text(m["id"])}, true)
	if e != nil || ledger["total"] != 2 {
		t.Fatal(ledger, e)
	}
}

func TestV11TaskPurgeRollsBackWhenReportLinksRemain(t *testing.T) {
	s := testStore(t)
	p := mustCreate(t, s, "projects", map[string]any{"name": "关联保护"})
	task := mustCreate(t, s, "tasks", map[string]any{"project_id": p["id"], "name": "原任务"})
	entry := mustCreate(t, s, "team_daily_entries", map[string]any{"project_id": p["id"], "log_date": "2026-12-02", "person_name": "旧人员", "content": "相关工作", "task_ids": []any{task["id"]}})
	if _, e := s.SoftDelete("tasks", text(task["id"]), map[string]any{"version": task["version"]}); e != nil {
		t.Fatal(e)
	}
	trash, e := getIncludingTrash(s.DB, "tasks", text(task["id"]), true)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.PurgeTrash("tasks", text(task["id"]), map[string]any{"version": trash["version"], "confirmation": "永久删除"}); e == nil {
		t.Fatal("linked task purged")
	}
	if _, e = getIncludingTrash(s.DB, "tasks", text(task["id"]), true); e != nil {
		t.Fatal("failed delete changed data", e)
	}
	// Detach explicitly, then the purge can complete.
	if _, e = s.UpdateTeamDailyEntry(text(entry["id"]), map[string]any{"version": entry["version"], "task_ids": []any{}}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.PurgeTrash("tasks", text(task["id"]), map[string]any{"version": trash["version"], "confirmation": "永久删除"}); e != nil {
		t.Fatal(e)
	}
	assertChain(t, s)
}

func TestV11LegacyEntryCanBindStableMemberAndKeepHistoricalSignature(t *testing.T) {
	s := testStore(t)
	p := mustCreate(t, s, "projects", map[string]any{"name": "历史人员"})
	m := mustLANMember(t, s, "原成员", []any{p["id"]}, nil)
	entry := mustCreate(t, s, "team_daily_entries", map[string]any{"project_id": p["id"], "log_date": "2026-12-01", "person_name": "旧自由署名", "content": "工作内容"})
	bound, e := s.UpdateTeamDailyEntry(text(entry["id"]), map[string]any{"version": entry["version"], "member_id": m["id"]})
	if e != nil || bound["member_id"] != m["id"] || bound["person_name"] != "原成员" {
		t.Fatal(bound, e)
	}
	current, e := s.SharedMember(text(m["id"]))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.UpdateLANMember(text(m["id"]), map[string]any{"version": current["version"], "name": "改名成员", "enabled": false}); e != nil {
		t.Fatal(e)
	}
	edited, e := s.UpdateTeamDailyEntry(text(entry["id"]), map[string]any{"version": bound["version"], "content": "补充旧周期成果"})
	if e != nil || edited["member_id"] != m["id"] || edited["person_name"] != "原成员" {
		t.Fatal(edited, e)
	}
	if _, e = s.CreateTeamDailyEntry(map[string]any{"project_id": p["id"], "log_date": "2026-12-02", "member_id": m["id"], "content": "不允许停用成员新增"}); e == nil {
		t.Fatal("disabled member used for new entry")
	}
}

func TestV11LedgerIncludesProjectPersonalReportsByHistoricalAuthor(t *testing.T) {
	s := testStore(t)
	p := mustCreate(t, s, "projects", map[string]any{"name": "个人历史报告"})
	mustCreate(t, s, "worklogs", map[string]any{"project_id": p["id"], "period_type": "month", "log_date": "2026-12-01", "content": "既有个人月报"})
	mustCreate(t, s, "worklogs", map[string]any{"period_type": "month", "log_date": "2026-12-01", "content": "跨项目报告不归入特定项目"})
	f := map[string]string{"date_from": "2026-12-15", "date_to": "2026-12-20", "person_name": "本人"}
	page, e := s.WorkLedger(text(p["id"]), f, true)
	if e != nil || page["total"] != 1 {
		t.Fatal(page, e)
	}
	row := mapItems(page["items"])[0]
	if row["source"] != "personal" || row["content"] != "既有个人月报" || row["date_to"] != "2026-12-31" {
		t.Fatal(row)
	}
	f["member_id"] = "same-name-does-not-grant-identity"
	page, e = s.WorkLedger(text(p["id"]), f, true)
	if e != nil || page["total"] != 0 {
		t.Fatal(page, e)
	}
}
