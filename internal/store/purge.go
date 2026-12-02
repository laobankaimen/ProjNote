package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
)

func (s *Store) PurgeTrash(kind, id string, input map[string]any) (map[string]any, error) {
	if !oneOf(kind, "projects", "tasks", "records", "issues", "worklogs", "time_entries", "reminders", "team_daily_entries", "project_daily_logs", "meeting_minutes", "requirements") {
		return nil, invalid("不支持永久删除此类内容")
	}
	for k := range input {
		if k != "version" && k != "confirmation" {
			return nil, invalid("未知删除字段")
		}
	}
	if input["confirmation"] != "永久删除" {
		return nil, invalid("请输入永久删除以确认")
	}
	result, err := s.write(func(tx *sql.Tx) (map[string]any, error) {
		before, err := getIncludingTrash(tx, kind, id, true)
		if err != nil {
			return nil, err
		}
		if !nonempty(before["deleted_at"]) {
			return nil, fail("conflict", "仅能永久删除回收站中的内容", 409)
		}
		if err = checkVersion(before, input["version"]); err != nil {
			return nil, err
		}
		if kind == "records" {
			var attachments []map[string]any
			raw, _ := json.Marshal(before["attachments"])
			_ = json.Unmarshal(raw, &attachments)
			for _, a := range attachments {
				if _, err = tx.Exec("INSERT OR IGNORE INTO attachment_gc(id,created_at)VALUES(?,?)", a["id"], now()); err != nil {
					return nil, err
				}
			}
			var active int
			if err = tx.QueryRow("SELECT count(*) FROM reminders WHERE record_id=? AND deleted_at=''", id).Scan(&active); err != nil {
				return nil, err
			}
			if active > 0 {
				return nil, fail("linked_content", "请先回收关联提醒", 409)
			}
			if _, err = tx.Exec("DELETE FROM reminders WHERE record_id=?", id); err != nil {
				return nil, err
			}
		}
		if kind == "tasks" {
			if _, err = tx.Exec("DELETE FROM task_reminders WHERE task_id=?", id); err != nil {
				return nil, err
			}
			var memberID string
			err = tx.QueryRow("SELECT member_id FROM lan_member_tasks WHERE task_id=?", id).Scan(&memberID)
			if err != nil && err != sql.ErrNoRows {
				return nil, err
			}
			if memberID != "" {
				member, e := lanMember(tx, memberID, false)
				if e != nil {
					return nil, e
				}
				if _, e = tx.Exec("DELETE FROM lan_member_tasks WHERE task_id=?", id); e != nil {
					return nil, e
				}
				if e = touchLANMemberScope(tx, memberID, member, "task_purge"); e != nil {
					return nil, e
				}
			}
			// JSON links are not foreign keys; do not silently leave dangling live references.
			var linked int
			if err = tx.QueryRow("SELECT count(*) FROM team_daily_entries e,json_each(e.task_ids) j WHERE j.value=?", id).Scan(&linked); err != nil {
				return nil, err
			}
			if linked > 0 {
				return nil, fail("linked_content", "人员日志仍关联此任务，请先移除关联或永久删除对应人员日志", 409)
			}
		}
		if kind == "requirements" {
			if _, err = tx.Exec("DELETE FROM requirement_task_links WHERE requirement_id=?", id); err != nil {
				return nil, err
			}
			if _, err = tx.Exec("INSERT INTO purge_permissions(entity_id)VALUES(?)", id); err != nil {
				return nil, err
			}
			if _, err = tx.Exec("DELETE FROM requirement_revisions WHERE requirement_id=?", id); err != nil {
				return nil, err
			}
			if _, err = tx.Exec("DELETE FROM purge_permissions WHERE entity_id=?", id); err != nil {
				return nil, err
			}
		}
		if _, err = tx.Exec("DELETE FROM "+kind+" WHERE id=? AND deleted_at!=''", id); err != nil {
			return nil, fail("linked_content", "仍有关联数据，请先处理关联条目；此次未删除", 409)
		}
		if _, err = tx.Exec("DELETE FROM search_doc WHERE entity_type=? AND entity_id=?", kind, id); err != nil {
			return nil, err
		}
		// Retain the immutable audit chain. Do not copy the full body yet again.
		summary := map[string]any{"id": id, "version": before["version"], "deleted_at": before["deleted_at"]}
		if err = audit(tx, kind, id, "purge", summary, map[string]any{"permanently_deleted": true}); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "id": id, "entity_type": kind}, nil
	})
	return result, err
}

// Files are removed only after the database transaction committed. Failed file
// removal stays queued and can be retried; other records (including trash) keep
// shared images alive. Mutations serialize on the same store lock.
func (s *Store) CleanAttachmentGarbage(remove func(string) (int64, error)) (int64, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	rows, err := s.DB.Query("SELECT id FROM attachment_gc WHERE removed=0")
	if err != nil {
		return 0, err
	}
	items, err := rawRows(rows)
	if err != nil {
		return 0, err
	}
	var freed int64
	for _, item := range items {
		id := text(item["id"])
		var count int
		if err = s.DB.QueryRow("SELECT count(*) FROM records r,json_each(r.attachments) a WHERE json_extract(a.value,'$.id')=?", id).Scan(&count); err != nil {
			return freed, err
		}
		if count > 0 {
			continue
		}
		n, e := remove(id)
		if e != nil {
			return freed, e
		}
		freed += n
		if _, e = s.DB.Exec("UPDATE attachment_gc SET removed=1 WHERE id=?", id); e != nil {
			return freed, e
		}
	}
	return freed, nil
}
func (s *Store) ReclaimDeletedSpace() error {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if _, err := s.DB.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return err
	}
	if _, err := s.DB.Exec("VACUUM"); err != nil {
		return fmt.Errorf("内容已删除，数据库空间整理未完成: %w", err)
	}
	_, err := s.DB.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}
