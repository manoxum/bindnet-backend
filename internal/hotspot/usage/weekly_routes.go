package usage

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"time"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/hotspot/respond"
)

// RegisterWeeklyRoutes expoe o consumo medio por hora da semana, no fuso de
// operacao. ?weeks= vai de 1 a 12 (padrao 4).
func RegisterWeeklyRoutes(mux *http.ServeMux, admin *auth.Administrator, db *sql.DB) {
	mux.HandleFunc("GET /api/hotspot/usage/weekly", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		weeks := 4
		if v, err := strconv.Atoi(r.URL.Query().Get("weeks")); err == nil && v >= 1 && v <= 12 {
			weeks = v
		}
		now := time.Now()
		hours, err := loadHourlyTotals(r.Context(), db, now.AddDate(0, 0, -7*weeks))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		respond.JSON(w, averageByWeekHour(hours, now, time.Local))
	}))
}

func loadHourlyTotals(ctx context.Context, db *sql.DB, since time.Time) ([]hourlyTotal, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT hour, download_bytes, upload_bytes FROM hotspot_hourly_usage WHERE hour > $1 ORDER BY hour`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hours := []hourlyTotal{}
	for rows.Next() {
		var h hourlyTotal
		if err := rows.Scan(&h.hour, &h.download, &h.upload); err != nil {
			return nil, err
		}
		hours = append(hours, h)
	}
	return hours, rows.Err()
}
