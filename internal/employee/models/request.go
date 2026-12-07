package models

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// FlexID menerima ID dalam bentuk angka (87), string ("87"), string kosong
// atau null. Nilai yang tidak bisa dibaca sebagai angka > 0 dianggap kosong
// (NULL) dan tidak pernah membuat request ditolak.
type FlexID int64

func (f *FlexID) UnmarshalJSON(b []byte) error {
	raw := strings.TrimSpace(string(b))
	if raw == "" || raw == "null" {
		*f = 0
		return nil
	}

	var num json.Number
	if err := json.Unmarshal(b, &num); err == nil {
		if n, err := num.Int64(); err == nil {
			*f = FlexID(n)
			return nil
		}
	}

	var str string
	if err := json.Unmarshal(b, &str); err == nil {
		if n, err := strconv.ParseInt(strings.TrimSpace(str), 10, 64); err == nil {
			*f = FlexID(n)
			return nil
		}
	}

	*f = 0
	return nil
}

// Int64Ptr mengembalikan nil untuk nilai kosong / <= 0 supaya tersimpan NULL.
func (f *FlexID) Int64Ptr() *int64 {
	if f == nil || *f <= 0 {
		return nil
	}
	v := int64(*f)
	return &v
}

type CreateEmployeeRequest struct {
	FullName     string     `json:"full_name" binding:"required,max=150"`
	Email        string     `json:"email" binding:"required,email,max=150"`
	PhoneNumber  string     `json:"phone_number" binding:"max=50"`
	JobTitle     string     `json:"job_title" binding:"max=100"`
	UnitCost     float64    `json:"unit_cost"`
	JoinDate     *time.Time `json:"join_date"`
	RoleID       int64      `json:"role_id" binding:"required"`
	DepartmentID *int64     `json:"department_id"`
	ReportsToID  *FlexID    `json:"reports_to_id"`
	Status       string     `json:"status" binding:"required,oneof=active inactive"`
	Notes        string     `json:"notes"`
}

type UpdateEmployeeRequest struct {
	FullName     *string    `json:"full_name,omitempty"`
	Email        *string    `json:"email,omitempty" binding:"omitempty,email,max=150"`
	PhoneNumber  *string    `json:"phone_number,omitempty"`
	JobTitle     *string    `json:"job_title,omitempty"`
	UnitCost     *float64   `json:"unit_cost,omitempty"`
	JoinDate     *time.Time `json:"join_date,omitempty"`
	RoleID       *int64     `json:"role_id,omitempty"`
	DepartmentID *int64     `json:"department_id,omitempty"`
	ReportsToID  *FlexID    `json:"reports_to_id,omitempty"`
	Status       *string    `json:"status,omitempty" binding:"omitempty,oneof=active inactive"`
	Notes        *string    `json:"notes,omitempty"`
}
