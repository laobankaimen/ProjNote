package store

import "time"

func periodOf(m map[string]any) string {
	if !nonempty(m["period_type"]) {
		return "day"
	}
	return text(m["period_type"])
}
func normalizeTeamPeriod(m map[string]any) error {
	p := periodOf(m)
	start, _, err := logPeriodBounds(text(m["log_date"]), p)
	if err != nil {
		return err
	}
	m["period_type"] = p
	m["log_date"] = start.Format("2006-01-02")
	return nil
}
func (s *Store) ProjectPeriodLog(projectID, date, period string) (map[string]any, error) {
	s.Mu.RLock()
	defer s.Mu.RUnlock()
	return projectPeriodDraft(s.DB, projectID, date, period)
}
func periodEnd(date, period string) string {
	_, end, err := logPeriodBounds(date, period)
	if err != nil {
		return date
	}
	return end.AddDate(0, 0, -1).Format(time.DateOnly)
}
