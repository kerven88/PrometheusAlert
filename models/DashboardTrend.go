package models

import (
	"strconv"
	"time"

	"github.com/astaxie/beego/orm"
)

const dashboardTrendDays = 7

type DashboardTrendDay struct {
	Date      string
	Label     string
	Recorded  int64
	Delivered int64
}

// GetDashboardTrend uses local calendar days, including days without records.
func GetDashboardTrend(now time.Time) ([]DashboardTrendDay, error) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	first := today.AddDate(0, 0, 1-dashboardTrendDays)
	days := make([]DashboardTrendDay, dashboardTrendDays)
	// Use explicit time boundaries to share the same buckets across the supported databases.
	buckets := "CASE"
	args := make([]interface{}, 0, dashboardTrendDays+1)
	for index := range days {
		date := first.AddDate(0, 0, index)
		days[index].Date = date.Format("2006-01-02")
		days[index].Label = date.Format("01-02")
		if index < len(days)-1 {
			buckets += " WHEN created_time < ? THEN " + strconv.Itoa(index)
			args = append(args, date.AddDate(0, 0, 1))
		}
	}
	buckets += " ELSE " + strconv.Itoa(len(days)-1) + " END"
	args = append(args, first, today.AddDate(0, 0, 1))
	var counts []struct {
		Bucket    int
		Recorded  int64
		Delivered int64
	}
	query := "SELECT " + buckets + " AS bucket, COUNT(*) AS recorded, " +
		"SUM(CASE WHEN alert_status IN ('success', 'firing', 'resolved') THEN 1 ELSE 0 END) AS delivered " +
		"FROM alert_record WHERE created_time >= ? AND created_time < ? GROUP BY bucket"
	if _, err := orm.NewOrm().Raw(query, args...).QueryRows(&counts); err != nil {
		return nil, err
	}
	for _, count := range counts {
		days[count.Bucket].Recorded = count.Recorded
		days[count.Bucket].Delivered = count.Delivered
	}
	return days, nil
}

// DashboardRecords uses the trend's local calendar boundaries, including DST changes.
func DashboardRecords(day time.Time, offset int) ([]AlertRecord, bool, error) {
	const size = 10
	var rows []AlertRecord
	_, err := orm.NewOrm().Raw(`SELECT created_time, alertname, alert_level, alert_status, summary, description, instance
 FROM alert_record WHERE created_time >= ? AND created_time < ?
 ORDER BY created_time DESC, id DESC LIMIT 11 OFFSET ?`, day, day.AddDate(0, 0, 1), offset).QueryRows(&rows)
	for i := range rows {
		rows[i].CreatedTime = rows[i].CreatedTime.In(day.Location())
	}
	if len(rows) > size {
		return rows[:size], true, err
	}
	return rows, false, err
}
