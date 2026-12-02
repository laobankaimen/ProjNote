package server

import "net/http"

// Shared identities are available even when LAN listening is disabled. Project
// selection only joins these existing identities; it never duplicates them.
func (s *Server) membersAPI(w http.ResponseWriter, r *http.Request, p []string) {
	if len(p) == 1 && r.Method == "GET" {
		result, err := s.Store.ListLANMembers(filtersOf(r))
		resourceResult(w, result, err, 200)
		return
	}
	if len(p) == 2 && r.Method == "GET" {
		result, err := s.Store.SharedMember(p[1])
		resourceResult(w, result, err, 200)
		return
	}
	if len(p) == 1 && r.Method == "POST" || len(p) == 2 && r.Method == "PATCH" {
		input, ok := body(w, r)
		if !ok {
			return
		}
		for k := range input {
			if k != "name" && k != "enabled" && k != "version" {
				writeError(w, 400, "validation", "人员管理仅修改姓名和启用状态")
				return
			}
		}
		if len(p) == 1 {
			result, err := s.Store.CreateLANMember(input)
			resourceResult(w, result, err, 201)
		} else {
			result, err := s.Store.UpdateLANMember(p[1], input)
			resourceResult(w, result, err, 200)
		}
		return
	}
	writeError(w, 405, "method_not_allowed", "请求方法无效")
}
