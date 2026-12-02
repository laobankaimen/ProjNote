package server

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
)

func (s *Server) workLedgerAPI(w http.ResponseWriter, r *http.Request, p []string) {
	if r.Method != "GET" || (len(p) != 3 && !(len(p) == 4 && p[3] == "export")) {
		writeError(w, 405, "method_not_allowed", "请求方法无效")
		return
	}
	export := len(p) == 4
	result, err := s.Store.WorkLedger(p[1], filtersOf(r), export)
	if err != nil {
		handleErr(w, err)
		return
	}
	if !export {
		jsonResult(w, 200, result)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="project-work.csv"`)
	_, _ = w.Write([]byte{0xef, 0xbb, 0xbf})
	out := csv.NewWriter(w)
	_ = out.Write([]string{"开始日期", "结束日期", "日志周期", "人员", "来源", "标题", "工作内容", "后续计划", "阻碍", "成员ID", "记录ID", "版本"})
	labels := map[string]string{"day": "日报", "week": "周报", "month": "月报", "project": "项目日志", "local": "负责人代填", "personal": "个人日志", "lan": "成员提交"}
	for _, row := range result["items"].([]map[string]any) {
		values := []string{}
		for _, key := range []string{"log_date", "date_to", "period_type", "person_name", "source", "title", "content", "next_plan", "blockers", "member_id", "id", "version"} {
			value := ""
			if row[key] != nil {
				value = fmt.Sprint(row[key])
			}
			if key == "period_type" || key == "source" {
				value = labels[value]
			}
			if strings.HasPrefix(strings.TrimLeft(value, " \t\r\n"), "=") || strings.ContainsAny(firstRune(strings.TrimLeft(value, " \t\r\n")), "+-@") {
				value = "'" + value
			}
			values = append(values, value)
		}
		_ = out.Write(values)
	}
	out.Flush()
}
func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return ""
}
