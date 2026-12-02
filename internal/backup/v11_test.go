package backup

import (
	"os"
	"path/filepath"
	"testing"

	"projnote/internal/store"
)

func TestV11SharedRosterPeriodsAndPurgeRestoreIndependently(t *testing.T) {
	root := t.TempDir()
	s, e := store.Open(root)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	m, e := s.CreateLANMember(map[string]any{"name": "共享人员"})
	if e != nil {
		t.Fatal(e)
	}
	p, e := s.Create("projects", map[string]any{"name": "周期备份", "member_ids": []any{m["id"]}})
	if e != nil {
		t.Fatal(e)
	}
	entry, e := s.CreateTeamDailyEntry(map[string]any{"project_id": p["id"], "member_id": m["id"], "period_type": "month", "log_date": "2026-12-02", "content": "本月成果"})
	if e != nil {
		t.Fatal(e)
	}
	draft, e := s.ProjectPeriodLog(p["id"].(string), "2026-12-02", "month")
	if e != nil {
		t.Fatal(e)
	}
	log, e := s.SaveProjectDailyLog(draft)
	if e != nil {
		t.Fatal(e)
	}
	record, e := s.Create("records", map[string]any{"content": "回收后不应复活"})
	if e != nil {
		t.Fatal(e)
	}
	deleted, e := s.SoftDelete("records", record["id"].(string), map[string]any{"version": record["version"]})
	if e != nil {
		t.Fatal(e)
	}
	v := deleted["items"].([]map[string]any)[0]["version"]
	if _, e = s.PurgeTrash("records", record["id"].(string), map[string]any{"version": v, "confirmation": "永久删除"}); e != nil {
		t.Fatal(e)
	}
	info, e := Create(root, s.DB)
	if e != nil {
		t.Fatal(e)
	}
	stage, _, e := Extract(filepath.Join(root, "backups", info.Name), t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(stage)
	target := t.TempDir()
	if e = Install(target, stage); e != nil {
		t.Fatal(e)
	}
	restored, e := store.Open(target)
	if e != nil {
		t.Fatal(e)
	}
	defer restored.Close()
	got, e := restored.GetTeamDailyEntry(entry["id"].(string))
	if e != nil || got["period_type"] != "month" || got["member_id"] != m["id"] {
		t.Fatal(got, e)
	}
	report, e := restored.GetProjectDailyLog(log["id"].(string))
	if e != nil || report["period_type"] != "month" || report["content"] != log["content"] {
		t.Fatal(report, e)
	}
	if _, e = restored.SharedMember(m["id"].(string)); e != nil {
		t.Fatal(e)
	}
	if _, e = restored.Get("records", record["id"].(string)); e == nil {
		t.Fatal("permanently deleted record revived")
	}
	result, e := restored.VerifyAudit()
	if e != nil || result["ok"] != true {
		t.Fatal(result, e)
	}
}
