package server

import (
	"net/http"
	"projnote/internal/files"
)

func (s *Server) purgeAPI(w http.ResponseWriter, r *http.Request, p []string) {
	if r.Method != "POST" {
		writeError(w, 405, "method_not_allowed", "请明确确认后永久删除")
		return
	}
	input, ok := body(w, r)
	if !ok {
		return
	}
	result, err := s.Store.PurgeTrash(p[1], p[2], input)
	if err != nil {
		handleErr(w, err)
		return
	}
	freed, cleanupErr := s.Store.CleanAttachmentGarbage((files.Storage{Root: s.DataDir}).RemoveUnused)
	result["freed_attachment_bytes"] = freed
	if cleanupErr != nil {
		result["warning"] = "内容已永久删除，部分未引用附件清理失败，可点击整理空间重试"
	}
	if err = s.Store.ReclaimDeletedSpace(); err != nil {
		result["warning"] = err.Error()
	}
	jsonResult(w, 200, result)
}
func (s *Server) trashCompactAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeError(w, 405, "method_not_allowed", "请求方法无效")
		return
	}
	freed, err := s.Store.CleanAttachmentGarbage((files.Storage{Root: s.DataDir}).RemoveUnused)
	if err != nil {
		handleErr(w, err)
		return
	}
	if err = s.Store.ReclaimDeletedSpace(); err != nil {
		handleErr(w, err)
		return
	}
	jsonResult(w, 200, map[string]any{"freed_attachment_bytes": freed})
}
