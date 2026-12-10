package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ganasa18/go-template/internal/employee/models"
	"github.com/ganasa18/go-template/pkg/apperror"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

type IEmployeeRepository interface {
	FindAll(ctx context.Context) ([]models.Employee, error)
	FindByID(ctx context.Context, id int64) (*models.Employee, error)

	Create(ctx context.Context, req models.CreateEmployeeRequest) (*models.CreateEmployee, error)
	Update(ctx context.Context, id int64, req models.UpdateEmployeeRequest) (*models.Employee, error)
	Delete(ctx context.Context, id int64) error

	IsEmailExist(ctx context.Context, email string) (bool, error)
	SaveActivationToken(ctx context.Context, token *models.UserActivation) error

	Tx(ctx context.Context, fn func(repo IEmployeeRepository) error) error
	GetTx() *gorm.DB
}

type repository struct {
	db *gorm.DB
}

func New(db *gorm.DB) IEmployeeRepository {
	return &repository{db: db}
}

func (r *repository) Tx(ctx context.Context, fn func(repo IEmployeeRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		repoTx := &repository{db: tx}
		return fn(repoTx)
	})
}

func (r *repository) GetTx() *gorm.DB {
	return r.db
}

func (r *repository) FindAll(ctx context.Context) ([]models.Employee, error) {
	var employees []models.Employee

	err := r.db.WithContext(ctx).
		Order("id DESC").
		Find(&employees).Error

	if err != nil {
		return nil, err
	}

	return employees, nil
}

func (r *repository) FindByID(ctx context.Context, id int64) (*models.Employee, error) {
	var employee models.Employee

	err := r.db.WithContext(ctx).
		Table("employees e").
		Select(`
			e.*,
			manager.full_name as reports_to_name
		`).
		Joins(`
			LEFT JOIN employees manager
			ON manager.id = e.reports_to_id
		`).
		Where("e.id = ?", id).
		Scan(&employee).Error

	if err != nil {
		return nil, err
	}

	if employee.ID == 0 {
		return nil, errors.New("employee tidak ditemukan")
	}

	return &employee, nil
}

func (r *repository) Update(ctx context.Context, id int64, req models.UpdateEmployeeRequest) (*models.Employee, error) {
	var employee models.Employee

	// cek data
	if err := r.db.WithContext(ctx).
		First(&employee, id).Error; err != nil {

		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("employee tidak ditemukan")
		}
		return nil, err
	}

	// mapping update
	updateData := map[string]interface{}{
		"full_name":     req.FullName,
		"email":         req.Email,
		"phone_number":  req.PhoneNumber,
		"job_title":     req.JobTitle,
		"unit_cost":     req.UnitCost,
		"join_date":     req.JoinDate,
		"role_id":       req.RoleID,
		"department_id": req.DepartmentID,
		"reports_to_id": req.ReportsToID.Int64Ptr(),
		"status":        req.Status,
		"notes":         req.Notes,
	}

	if err := r.db.WithContext(ctx).
		Model(&employee).
		Updates(updateData).Error; err != nil {
		return nil, mapWriteError(err)
	}

	// ambil data terbaru
	err := r.db.WithContext(ctx).
		Table("employees e").
		Select(`
			e.*,
			manager.full_name as reports_to_name
		`).
		Joins(`
			LEFT JOIN employees manager
			ON manager.id = e.reports_to_id
		`).
		Where("e.id = ?", id).
		Scan(&employee).Error

	if err != nil {
		return nil, err
	}

	if employee.ID == 0 {
		return nil, errors.New("employee tidak ditemukan")
	}

	return &employee, nil
}

func (r *repository) Delete(ctx context.Context, id int64) error {
	result := r.db.WithContext(ctx).
		Delete(&models.Employee{}, id)

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return errors.New("employee tidak ditemukan")
	}

	return nil
}

func (r *repository) Create(ctx context.Context, req models.CreateEmployeeRequest) (*models.CreateEmployee, error) {
	if req.DepartmentID != nil && *req.DepartmentID <= 0 {
		req.DepartmentID = nil
	}

	emp := models.CreateEmployee{
		FullName:     req.FullName,
		Email:        req.Email,
		PhoneNumber:  req.PhoneNumber,
		JobTitle:     req.JobTitle,
		UnitCost:     req.UnitCost,
		JoinDate:     req.JoinDate,
		RoleID:       req.RoleID,
		DepartmentID: req.DepartmentID,
		ReportsToID:  req.ReportsToID.Int64Ptr(),
		Status:       req.Status,
		Notes:        req.Notes,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	if err := r.db.WithContext(ctx).Create(&emp).Error; err != nil {
		return nil, mapWriteError(err)
	}

	return &emp, nil
}

func (r *repository) IsEmailExist(ctx context.Context, email string) (bool, error) {
	var count int64

	err := r.db.WithContext(ctx).
		Model(&models.Employee{}).
		Where("email = ?", email).
		Count(&count).Error

	return count > 0, err
}

func (r *repository) SaveActivationToken(ctx context.Context, token *models.UserActivation) error {
	return r.db.WithContext(ctx).Create(token).Error
}

func (r *repository) CreateUserTx(ctx context.Context, tx *gorm.DB, user *models.User) error {
	return tx.WithContext(ctx).Create(user).Error
}

func mapWriteError(err error) error {
	if err == nil {
		return nil
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.ConstraintName {
		case "fk_employee_role":
			return apperror.BadRequest("role_id tidak valid")
		case "fk_employee_department":
			return apperror.BadRequest("department_id tidak valid")
		case "fk_employee_manager":
			return apperror.BadRequest("reports_to_id tidak valid")
		}

		switch pgErr.Code {
		case "23503":
			return apperror.BadRequest("referensi data employee tidak valid")
		case "23505":
			if strings.HasSuffix(pgErr.ConstraintName, "_pkey") {
				// Bentrok primary key = sequence ID tidak sinkron; biarkan
				// service mencatat dan melaporkannya dengan jelas.
				return err
			}
			return apperror.Conflict("data employee sudah terdaftar")
		}
	}

	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "fk_employee_role") {
		return apperror.BadRequest("role_id tidak valid")
	}
	if strings.Contains(msg, "fk_employee_department") {
		return apperror.BadRequest("department_id tidak valid")
	}
	if strings.Contains(msg, "fk_employee_manager") {
		return apperror.BadRequest("reports_to_id tidak valid")
	}

	return err
}
