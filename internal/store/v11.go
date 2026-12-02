package store

import "database/sql"

func migrateV11(tx *sql.Tx) error {
	_, err := tx.Exec(`
ALTER TABLE project_daily_logs ADD COLUMN period_type TEXT NOT NULL DEFAULT 'day' CHECK(period_type IN('day','week','month'));
DROP INDEX project_daily_log_active;
CREATE UNIQUE INDEX project_daily_log_active ON project_daily_logs(project_id,period_type,log_date,variant) WHERE deleted_at='';
ALTER TABLE team_daily_entries ADD COLUMN period_type TEXT NOT NULL DEFAULT 'day' CHECK(period_type IN('day','week','month'));
ALTER TABLE team_daily_entries ADD COLUMN member_id TEXT REFERENCES lan_members(id);
DROP INDEX team_daily_entry_active;
CREATE UNIQUE INDEX team_daily_entry_active ON team_daily_entries(project_id,log_date,period_type,COALESCE('member:'||member_id,'name:'||person_name)) WHERE deleted_at='';
CREATE INDEX worklogs_project_date ON worklogs(project_id,log_date) WHERE deleted_at='';
CREATE INDEX audit_entity_action ON audit(entity_type,entity_id,action,id);
CREATE TABLE attachment_gc(id TEXT PRIMARY KEY,created_at TEXT NOT NULL,removed INTEGER NOT NULL DEFAULT 0);
CREATE TABLE purge_permissions(entity_id TEXT PRIMARY KEY);
DROP TRIGGER requirement_revisions_immutable_delete;
CREATE TRIGGER requirement_revisions_immutable_delete BEFORE DELETE ON requirement_revisions WHEN NOT EXISTS(SELECT 1 FROM purge_permissions WHERE entity_id=old.requirement_id) BEGIN SELECT RAISE(ABORT,'requirement revision is immutable');END;
PRAGMA user_version=11;`)
	return err
}
