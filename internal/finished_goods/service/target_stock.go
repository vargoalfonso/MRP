package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	fgModels "github.com/ganasa18/go-template/internal/finished_goods/models"
)

// defaultWorkingDays dipakai bila working days bulan berjalan belum diisi
// di System Settings (sama dengan default modul inventory).
const defaultWorkingDays = 20

// computeSafetyStockTarget menghitung Target Stock Finished Goods:
//
//		target = CEIL( PRL bulan berjalan / working days × constanta safety stock )
//
//	  - Bulan berjalan = bulan sekarang (WIB), format period "December-2026".
//	  - Working days dari global_parameters (System Settings > Working Days,
//	    parameter_group 'planning'), status active, period bulan berjalan.
//	    Bila belum diisi: 20.
//	  - PRL = total PRL approved untuk uniq di bulan berjalan.
//	  - Constanta dari safety_stock_parameters (Finished Goods, Active).
//	    calc type "percentage" memakai constanta / 100; "forecast" tidak memakai rumus ini.
//
// Mengembalikan nil bila tidak ada safety stock parameter (pemanggil lalu
// memakai min_stock kanban seperti perilaku lama).
func (s *service) computeSafetyStockTarget(ctx context.Context, uniqCode string) (*float64, *fgModels.FGTargetStockCalc) {
	db := s.db.WithContext(ctx)

	// 1. Safety stock parameter (Finished Goods, aktif).
	var ss struct {
		CalculationType string  `gorm:"column:calculation_type"`
		Constanta       float64 `gorm:"column:constanta"`
	}
	res := db.Raw(`
		SELECT calculation_type, constanta
		FROM safety_stock_parameters
		WHERE item_uniq_code = ?
		  AND LOWER(REPLACE(REPLACE(inventory_type, '-', '_'), ' ', '_')) = 'finished_goods'
		  AND COALESCE(status, 'Active') ILIKE 'active'
		ORDER BY updated_at DESC, id DESC
		LIMIT 1
	`, uniqCode).Scan(&ss)
	if res.Error != nil || res.RowsAffected == 0 {
		return nil, nil
	}

	calcType := strings.ToLower(strings.TrimSpace(ss.CalculationType))
	multiplier := ss.Constanta
	switch {
	case strings.Contains(calcType, "percentage"):
		calcType = "percentage"
		multiplier = ss.Constanta / 100
	case strings.Contains(calcType, "forecast"):
		return nil, nil
	default:
		calcType = "days"
	}

	// 2. Bulan berjalan (WIB). Period di aplikasi berformat "December-2026";
	//    format pendek "Dec-26" ikut dicocokkan untuk data lama.
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	now := time.Now().In(loc)
	period := now.Format("January-2006")
	periodShort := now.Format("Jan-06")

	// 3. Working days bulan berjalan.
	var wd struct {
		WorkingDays int `gorm:"column:working_days"`
	}
	db.Raw(`
		SELECT working_days
		FROM global_parameters
		WHERE LOWER(TRIM(parameter_group)) IN ('planning', 'working_days')
		  AND COALESCE(status, 'active') ILIKE 'active'
		  AND LOWER(TRIM(period)) IN (LOWER(?), LOWER(?))
		  AND working_days > 0
		ORDER BY id DESC
		LIMIT 1
	`, period, periodShort).Scan(&wd)
	workingDays := wd.WorkingDays
	if workingDays <= 0 {
		workingDays = defaultWorkingDays
	}

	// 4. Total PRL approved bulan berjalan.
	var prl struct {
		Total float64 `gorm:"column:total"`
	}
	if err := db.Raw(`
		SELECT COALESCE(SUM(quantity), 0) AS total
		FROM prls
		WHERE uniq_code = ?
		  AND LOWER(TRIM(forecast_period)) IN (LOWER(?), LOWER(?))
		  AND status = 'approved'
		  AND deleted_at IS NULL
	`, uniqCode, period, periodShort).Scan(&prl).Error; err != nil {
		return nil, nil
	}

	dailyUsage := prl.Total / float64(workingDays)
	safetyQty := math.Ceil(dailyUsage * multiplier)

	// 5. Bulatkan ke atas ke kelipatan kanban (kanban parameter aktif).
	//    Contoh: 251 dengan kanban 100 -> 300.
	var kp struct {
		KanbanQty int `gorm:"column:kanban_qty"`
	}
	db.Raw(`
		SELECT kanban_qty
		FROM kanban_parameters
		WHERE item_uniq_code = ?
		  AND COALESCE(status, 'active') ILIKE 'active'
		ORDER BY updated_at DESC, id DESC
		LIMIT 1
	`, uniqCode).Scan(&kp)

	target := safetyQty
	formula := fmt.Sprintf("ceil(%.0f / %d x %g) = %.0f", prl.Total, workingDays, ss.Constanta, safetyQty)
	if kp.KanbanQty > 0 {
		target = math.Ceil(safetyQty/float64(kp.KanbanQty)) * float64(kp.KanbanQty)
		formula += fmt.Sprintf(" -> dibulatkan ke kanban %d = %.0f", kp.KanbanQty, target)
	}

	return &target, &fgModels.FGTargetStockCalc{
		Formula:         formula,
		Period:          period,
		PRLTotal:        prl.Total,
		WorkingDays:     workingDays,
		DailyUsage:      dailyUsage,
		CalculationType: calcType,
		Constanta:       ss.Constanta,
		Result:          target,
	}
}
