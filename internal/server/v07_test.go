package server

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"projnote/internal/files"
)

func TestV07SharedMembersReportsAndCompleteCSV(t *testing.T) {
	s := testServer(t)
	member := exportJSON(t, s, "POST", "/api/members", map[string]any{"name": "王工"}, 201)
	exportJSON(t, s, "POST", "/api/members", map[string]any{"name": "不允许偷偷授权", "project_ids": []any{"other"}}, 400)
	p := exportJSON(t, s, "POST", "/api/projects", map[string]any{"name": "周期项目", "member_ids": []any{member["id"]}}, 201)
	pid := p["id"].(string)
	for _, period := range []string{"day", "week", "month"} {
		draft := exportJSON(t, s, "POST", "/api/project-daily-logs/generate", map[string]any{"project_id": pid, "log_date": "2026-12-02", "period_type": period}, 200)
		draft["period_type"] = period
		saved := exportJSON(t, s, "POST", "/api/project-daily-logs", draft, 201)
		if saved["period_type"] != period {
			t.Fatal(saved)
		}
		exportJSON(t, s, "POST", "/api/project-daily-logs", draft, 409)
	}
	// More than the maximum API page size: exports must not stop at one page.
	for i := 0; i < 503; i++ {
		name := fmt.Sprintf("历史人员%03d", i)
		if i == 0 {
			name = "  =HYPERLINK(1)"
		}
		_, err := s.Store.CreateTeamDailyEntry(map[string]any{"project_id": pid, "log_date": "2026-12-01", "person_name": name, "content": "逗号,引号\"与换行\n第二行", "next_plan": "\t+公式不执行"})
		if err != nil {
			t.Fatal(err)
		}
	}
	base := "/api/projects/" + pid + "/work-ledger?date_from=2026-01-01&date_to=2026-12-31"
	page := exportJSON(t, s, "GET", base+"&limit=2", nil, 200)
	if page["total"] != float64(503) || len(page["items"].([]any)) != 2 {
		t.Fatal(page)
	}
	w := call(s, "GET", strings.Replace(base, "work-ledger?", "work-ledger/export?", 1)+"&limit=2&offset=502", "", nil)
	if w.Code != 200 || !strings.HasPrefix(w.Body.String(), "\xef\xbb\xbf") {
		t.Fatal(w.Code, w.Body.String())
	}
	rows, e := csv.NewReader(strings.NewReader(strings.TrimPrefix(w.Body.String(), "\xef\xbb\xbf"))).ReadAll()
	if e != nil || len(rows) != 504 {
		t.Fatal(len(rows), e)
	}
	var safe bool
	for _, row := range rows[1:] {
		if strings.Contains(row[3], "HYPERLINK") {
			safe = strings.HasPrefix(row[3], "'")
		}
		if row[6] != "逗号,引号\"与换行\n第二行" || !strings.HasPrefix(row[7], "'") {
			t.Fatal("CSV changed body or unsafe formula", row)
		}
	}
	if !safe {
		t.Fatal("unsafe name in CSV")
	}
	exportJSON(t, s, "GET", base+"&scope=project&member_id="+member["id"].(string), nil, 400)
	exportJSON(t, s, "GET", base+"&period_type=year", nil, 400)
	exportJSON(t, s, "GET", "/api/projects/"+pid+"/work-ledger?date_from=2026-12-31&date_to=2026-01-01", nil, 400)
}

func TestV07PurgeSharedImageAndStaleUploadReference(t *testing.T) {
	s := testServer(t)
	// Use the real image storage and validation, never arbitrary file paths.
	storage := files.Storage{Root: s.DataDir}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	saved, err := storage.Save("共用.png", &buffer)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(saved)
	var attachment map[string]any
	if err = json.Unmarshal(raw, &attachment); err != nil {
		t.Fatal(err)
	}
	input := map[string]any{"content": "共用图片", "attachments": []any{attachment}}
	a := exportJSON(t, s, "POST", "/api/records", input, 201)
	b := exportJSON(t, s, "POST", "/api/records", input, 201)
	purge := func(record map[string]any) {
		id := record["id"].(string)
		exportJSON(t, s, "DELETE", "/api/records/"+id, map[string]any{"version": record["version"]}, 200)
		page := exportJSON(t, s, "GET", "/api/trash?kind=records", nil, 200)
		var version any
		for _, item := range page["items"].([]any) {
			row := item.(map[string]any)
			if row["id"] == id {
				version = row["version"]
			}
		}
		exportJSON(t, s, "POST", "/api/trash/records/"+id+"/purge", map[string]any{"version": version}, 400)
		exportJSON(t, s, "POST", "/api/trash/records/"+id+"/purge", map[string]any{"version": version, "confirmation": "永久删除"}, 200)
		exportJSON(t, s, "GET", "/api/records/"+id, nil, 404)
	}
	purge(a)
	dir := filepath.Join(s.DataDir, "attachments", attachment["id"].(string))
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("shared image removed", err)
	}
	purge(b)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("unused image retained", err)
	}
	// A request validated just before purge cannot reintroduce a removed image.
	if _, err := s.Store.Create("records", input); err == nil {
		t.Fatal("reused purged attachment ID accepted")
	}
	exportJSON(t, s, "POST", "/api/trash/compact", map[string]any{}, 200)
	if result := exportJSON(t, s, "GET", "/api/audit/verify", nil, 200); result["ok"] != true {
		t.Fatal(result)
	}
}
