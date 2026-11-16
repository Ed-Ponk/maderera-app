package domain

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID                 uuid.UUID
	Email              string
	FullName           string
	PasswordHash       string
	RoleID             string
	IsActive           bool
	MustChangePassword bool
	TokenVersion       int
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type UserWithWarehouses struct {
	User
	Warehouses []Warehouse
}

type Role struct {
	ID          string
	Description string
	CreatedAt   time.Time
}

type Warehouse struct {
	ID        uuid.UUID
	Code      string
	Name      string
	Address   string
	IsMain    bool
	IsActive  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type RefreshToken struct {
	ID        uuid.UUID
	FamilyID  uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	IsUsed    bool
	IsRevoked bool
	ExpiresAt time.Time
	CreatedAt time.Time
	UsedAt    *time.Time
}
