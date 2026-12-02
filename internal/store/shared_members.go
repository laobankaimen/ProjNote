package store

import "database/sql"

func joinInitialMembers(tx *sql.Tx, projectID string, value any) error {
	ids, err := stringIDs(value)
	if err != nil {
		return err
	}
	for _, id := range ids {
		member, err := lanMember(tx, text(id), true)
		if err != nil {
			return invalid("初始项目成员不存在或已停用")
		}
		if _, err = tx.Exec("INSERT INTO lan_member_projects(member_id,project_id)VALUES(?,?)", id, projectID); err != nil {
			return err
		}
		if err = touchLANMemberScope(tx, text(id), member, "project_join"); err != nil {
			return err
		}
	}
	return nil
}
