package domain

import (
	"errors"
	"regexp"
	"time"

	"github.com/google/uuid"
)

var warehouseCodeRegex = regexp.MustCompile(`^[A-Z0-9_]{3,20}$`)

// ValidateWarehouseCode valida que el código de sede sea canónico:
// entre 3 y 20 caracteres alfanuméricos en mayúsculas (ej. PAITA, CHICLAYO, TALARA).
func ValidateWarehouseCode(code string) error {
	if !warehouseCodeRegex.MatchString(code) {
		return errors.New("el código de sede debe tener entre 3 y 20 caracteres en mayúsculas, dígitos o guion bajo (ej. PAITA, CHICLAYO, TALARA)")
	}
	return nil
}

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
