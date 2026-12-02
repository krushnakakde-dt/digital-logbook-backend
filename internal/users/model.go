package users

import "time"

// User is a user as the admin sees it.
type User struct {
	ID           int64      `json:"id"`
	Username     string     `json:"username"`
	FullName     string     `json:"full_name"`
	Role         string     `json:"role"`
	PlantID      *int64     `json:"plant_id"`
	PlantCode    *string    `json:"plant_code"`
	EmployeeID   *int64     `json:"employee_id"`
	EmployeeCode *string    `json:"employee_code"`
	EmployeeName *string    `json:"employee_name"`
	MachineIDs   []int64    `json:"machine_ids"`
	Active       bool       `json:"active"`
	LastLoginAt  *time.Time `json:"last_login_at"`
	CreatedAt    time.Time  `json:"created_at"`
}

// CreateInput is a new user.
type CreateInput struct {
	Username   string  `json:"username"`
	FullName   string  `json:"full_name"`
	Role       string  `json:"role"`
	PlantID    *int64  `json:"plant_id"`
	EmployeeID *int64  `json:"employee_id"`
	MachineIDs []int64 `json:"machine_ids"`
	Password   string  `json:"password"`
}

// UpdateInput changes a user. The username cannot change.
type UpdateInput struct {
	FullName   string  `json:"full_name"`
	Role       string  `json:"role"`
	PlantID    *int64  `json:"plant_id"`
	EmployeeID *int64  `json:"employee_id"`
	MachineIDs []int64 `json:"machine_ids"`
	Active     bool    `json:"active"`
}

// ListFilter limits the list.
type ListFilter struct {
	Search          string
	IncludeInactive bool
}
