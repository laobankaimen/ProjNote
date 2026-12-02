package store

import (
	"sort"
	"strconv"
	"strings"
)

// WorkLedger reads saved report content, never the current task description.
// Daily/weekly/monthly reports are separate rows; overlapping periods are not
// added together as if they were independent working hours.
func (s *Store) WorkLedger(projectID string, filters map[string]string, export bool) (map[string]any, error) {
	s.Mu.RLock()
	defer s.Mu.RUnlock()
	if _, err := get(s.DB, "projects", projectID); err != nil {
		return nil, err
	}
	from, to := filters["date_from"], filters["date_to"]
	if from == "" || to == "" || !validDate(from) || !validDate(to) || from > to {
		return nil, invalid("请选择有效的开始、结束日期")
	}
	period := filters["period_type"]
	if period != "" && !oneOf(period, "day", "week", "month") {
		return nil, invalid("请选择日报、周报或月报")
	}
	scope := filters["scope"]
	if scope == "" {
		scope = "people"
	}
	if !oneOf(scope, "people", "project") {
		return nil, invalid("工作明细类型无效")
	}
	if len([]rune(filters["q"])) > 200 {
		return nil, invalid("搜索关键词不能超过 200 字")
	}
	person, member := filters["person_name"], filters["member_id"]
	if scope == "project" && (person != "" || member != "") {
		return nil, invalid("项目整份日志请按项目查询，按人查询请选择人员日志")
	}
	rowsOut := []map[string]any{}
	appendRow := func(row map[string]any) {
		p := periodOf(row)
		end := periodEnd(text(row["log_date"]), p)
		if text(row["log_date"]) > to || end < from || period != "" && p != period {
			return
		}
		row["date_to"] = end
		row["period_type"] = p
		row["project_id"] = projectID
		rowsOut = append(rowsOut, row)
	}
	if scope == "project" {
		rows, err := s.DB.Query("SELECT id,log_date,period_type,title,content,version,updated_at FROM project_daily_logs WHERE project_id=? AND deleted_at='' AND log_date<=? ORDER BY log_date DESC,id", projectID, to)
		if err != nil {
			return nil, err
		}
		items, err := rawRows(rows)
		if err != nil {
			return nil, err
		}
		for _, row := range items {
			row["source"] = "project"
			row["person_name"] = "全项目"
			appendRow(row)
		}
	} else {
		rows, err := s.DB.Query("SELECT id,log_date,period_type,COALESCE(member_id,'') AS member_id,person_name,content,next_plan,blockers,version,updated_at FROM team_daily_entries WHERE project_id=? AND deleted_at='' AND log_date<=? ORDER BY log_date DESC,id", projectID, to)
		if err != nil {
			return nil, err
		}
		items, err := rawRows(rows)
		if err != nil {
			return nil, err
		}
		for _, row := range items {
			if member != "" && text(row["member_id"]) != member || person != "" && text(row["person_name"]) != person {
				continue
			}
			row["source"] = "local"
			appendRow(row)
		}
		// Personal reports retain their original entered-by signature. Do not
		// guess a stable identity from a potentially duplicated display name.
		rows, err = s.DB.Query("SELECT w.id,w.log_date,w.period_type,w.title,w.content,w.version,w.updated_at,COALESCE((SELECT operator FROM audit a WHERE a.entity_type='worklogs' AND a.entity_id=w.id AND a.action='create' ORDER BY a.id LIMIT 1),'未记录署名') AS person_name FROM worklogs w WHERE w.project_id=? AND w.deleted_at='' AND w.log_date<=? ORDER BY w.log_date DESC,w.id", projectID, to)
		if err != nil {
			return nil, err
		}
		personal, err := rawRows(rows)
		if err != nil {
			return nil, err
		}
		for _, row := range personal {
			if member != "" || person != "" && text(row["person_name"]) != person {
				continue
			}
			row["source"] = "personal"
			appendRow(row)
		}
		if period == "" || period == "day" {
			rows, err = s.DB.Query("SELECT id,work_date AS log_date,member_id,member_name AS person_name,content,next_plan,blockers,minutes,version,updated_at FROM lan_daily_entries WHERE project_id=? AND work_date>=? AND work_date<=?", projectID, from, to)
			if err != nil {
				return nil, err
			}
			items, err = rawRows(rows)
			if err != nil {
				return nil, err
			}
			for _, row := range items {
				if member != "" && text(row["member_id"]) != member || person != "" && text(row["person_name"]) != person {
					continue
				}
				row["source"] = "lan"
				appendRow(row)
			}
		}
	}
	sort.Slice(rowsOut, func(i, j int) bool {
		a, b := rowsOut[i], rowsOut[j]
		if a["log_date"] != b["log_date"] {
			return text(a["log_date"]) > text(b["log_date"])
		}
		if a["person_name"] != b["person_name"] {
			return text(a["person_name"]) < text(b["person_name"])
		}
		return text(a["source"])+text(a["id"]) < text(b["source"])+text(b["id"])
	})
	if needle := strings.TrimSpace(filters["q"]); needle != "" {
		filtered := []map[string]any{}
		for _, r := range rowsOut {
			if strings.Contains(text(r["content"])+text(r["title"])+text(r["next_plan"])+text(r["blockers"]), needle) {
				filtered = append(filtered, r)
			}
		}
		rowsOut = filtered
	}
	total := len(rowsOut)
	if !export {
		offset, _ := strconv.Atoi(filters["offset"])
		if offset < 0 {
			offset = 0
		}
		if offset > total {
			offset = total
		}
		end := offset + pageLimit(filters, 30)
		if end > total {
			end = total
		}
		rowsOut = rowsOut[offset:end]
	}
	legacy := []string{}
	rows, err := s.DB.Query("SELECT person_name FROM (SELECT person_name FROM team_daily_entries WHERE project_id=? AND deleted_at='' AND COALESCE(member_id,'')='' UNION SELECT COALESCE((SELECT operator FROM audit a WHERE a.entity_type='worklogs' AND a.entity_id=w.id AND a.action='create' ORDER BY a.id LIMIT 1),'未记录署名') FROM worklogs w WHERE w.project_id=? AND w.deleted_at='') ORDER BY person_name", projectID, projectID)
	if err != nil {
		return nil, err
	}
	list, err := rawRows(rows)
	if err != nil {
		return nil, err
	}
	for _, item := range list {
		legacy = append(legacy, text(item["person_name"]))
	}
	return map[string]any{"legacy_people": legacy, "items": rowsOut, "total": total, "next_cursor": "", "scope": scope, "date_from": from, "date_to": to}, nil
}
