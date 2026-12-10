package repositories

import (
	"context"
	"errors"
	"fmt"
	"maderera/backend/internal/identity/domain"
	"maderera/backend/platform/httpx/middleware"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "maderera/backend/platform/errors"
)

type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (commandTag pgconn.CommandTag, err error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// =============================================================================
// UserRepository
// =============================================================================

type UserRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
	GetByIDForUpdateWithTx(ctx context.Context, tx DBTX, id uuid.UUID) (*domain.User, error)
	GetSessionUser(ctx context.Context, id uuid.UUID) (*middleware.SessionUser, error)
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	GetByEmailForUpdateWithTx(ctx context.Context, tx DBTX, email string) (*domain.User, error)
	Count(ctx context.Context) (int, error)
	Create(ctx context.Context, user *domain.User) error
	UpdatePassword(ctx context.Context, id uuid.UUID, newHash string, mustChange bool) error
	UpdatePasswordWithTx(ctx context.Context, tx DBTX, id uuid.UUID, newHash string, mustChange bool) error
	IncrementTokenVersion(ctx context.Context, id uuid.UUID) (int, error)
	IncrementTokenVersionWithTx(ctx context.Context, tx DBTX, id uuid.UUID) (int, error)
	GetUserWarehouses(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
	GetUserWarehousesWithTx(ctx context.Context, tx DBTX, userID uuid.UUID) ([]uuid.UUID, error)
	AssignUserWarehouses(ctx context.Context, userID uuid.UUID, warehouseIDs []uuid.UUID) error
	UpdateRole(ctx context.Context, id uuid.UUID, newRole string) error
	ReplaceUserWarehouses(ctx context.Context, userID uuid.UUID, warehouseIDs []uuid.UUID) error
	ListUsersWithWarehouses(ctx context.Context) ([]domain.UserWithWarehouses, error)
	UpdateUser(ctx context.Context, id uuid.UUID, fullName string, roleID string, isActive bool) error
	DeactivateWithLastOwnerCheck(ctx context.Context, id uuid.UUID) error
	ActivateUser(ctx context.Context, id uuid.UUID) error
	UpdateRoleWithLastOwnerCheck(ctx context.Context, id uuid.UUID, newRole string) error
	ResetPassword(ctx context.Context, id uuid.UUID, newHash string) error
}

type pgxUserRepository struct {
	pool *pgxpool.Pool
}

func NewUserRepository(pool *pgxpool.Pool) UserRepository {
	return &pgxUserRepository{pool: pool}
}

func (r *pgxUserRepository) GetSessionUser(ctx context.Context, id uuid.UUID) (*middleware.SessionUser, error) {
	u, err := r.GetByID(ctx, id)
	if err != nil || u == nil {
		return nil, err
	}
	return &middleware.SessionUser{
		ID:                 u.ID,
		Email:              u.Email,
		RoleID:             u.RoleID,
		IsActive:           u.IsActive,
		MustChangePassword: u.MustChangePassword,
		TokenVersion:       u.TokenVersion,
	}, nil
}

func (r *pgxUserRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	return r.getByID(ctx, r.pool, id, false)
}

func (r *pgxUserRepository) GetByIDForUpdateWithTx(ctx context.Context, tx DBTX, id uuid.UUID) (*domain.User, error) {
	return r.getByID(ctx, tx, id, true)
}

func (r *pgxUserRepository) getByID(ctx context.Context, q DBTX, id uuid.UUID, forUpdate bool) (*domain.User, error) {
	query := `
		SELECT id, email, full_name, password_hash, role_id, is_active, must_change_password, token_version, created_at, updated_at
		FROM users
		WHERE id = $1
	`
	if forUpdate {
		query += " FOR UPDATE"
	}
	var u domain.User
	err := q.QueryRow(ctx, query, id).Scan(
		&u.ID, &u.Email, &u.FullName, &u.PasswordHash, &u.RoleID,
		&u.IsActive, &u.MustChangePassword, &u.TokenVersion,
		&u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("error obteniendo usuario por id: %w", err)
	}
	return &u, nil
}

func (r *pgxUserRepository) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	return r.getByEmail(ctx, r.pool, email, false)
}

func (r *pgxUserRepository) GetByEmailForUpdateWithTx(ctx context.Context, tx DBTX, email string) (*domain.User, error) {
	return r.getByEmail(ctx, tx, email, true)
}

func (r *pgxUserRepository) getByEmail(ctx context.Context, q DBTX, email string, forUpdate bool) (*domain.User, error) {
	query := `
		SELECT id, email, full_name, password_hash, role_id, is_active, must_change_password, token_version, created_at, updated_at
		FROM users
		WHERE LOWER(email) = LOWER($1)
	`
	if forUpdate {
		query += " FOR UPDATE"
	}
	var u domain.User
	err := q.QueryRow(ctx, query, email).Scan(
		&u.ID, &u.Email, &u.FullName, &u.PasswordHash, &u.RoleID,
		&u.IsActive, &u.MustChangePassword, &u.TokenVersion,
		&u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("error obteniendo usuario por email: %w", err)
	}
	return &u, nil
}

func (r *pgxUserRepository) Count(ctx context.Context) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx, "SELECT COUNT(*) FROM users").Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("error contando usuarios: %w", err)
	}
	return count, nil
}

func (r *pgxUserRepository) Create(ctx context.Context, u *domain.User) error {
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	query := `
		INSERT INTO users (id, email, full_name, password_hash, role_id, is_active, must_change_password, token_version)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	_, err := r.pool.Exec(
		ctx, query,
		u.ID, u.Email, u.FullName, u.PasswordHash, u.RoleID,
		u.IsActive, u.MustChangePassword, u.TokenVersion,
	)
	if err != nil {
		return fmt.Errorf("error insertando usuario: %w", err)
	}
	return nil
}

func (r *pgxUserRepository) UpdatePassword(ctx context.Context, id uuid.UUID, newHash string, mustChange bool) error {
	return r.UpdatePasswordWithTx(ctx, r.pool, id, newHash, mustChange)
}

func (r *pgxUserRepository) UpdatePasswordWithTx(ctx context.Context, tx DBTX, id uuid.UUID, newHash string, mustChange bool) error {
	query := `
		UPDATE users
		SET password_hash = $2, must_change_password = $3, updated_at = now()
		WHERE id = $1
	`
	_, err := tx.Exec(ctx, query, id, newHash, mustChange)
	if err != nil {
		return fmt.Errorf("error actualizando contrasena de usuario: %w", err)
	}
	return nil
}

func (r *pgxUserRepository) IncrementTokenVersion(ctx context.Context, id uuid.UUID) (int, error) {
	return r.IncrementTokenVersionWithTx(ctx, r.pool, id)
}

func (r *pgxUserRepository) IncrementTokenVersionWithTx(ctx context.Context, tx DBTX, id uuid.UUID) (int, error) {
	query := `
		UPDATE users
		SET token_version = token_version + 1, updated_at = now()
		WHERE id = $1
		RETURNING token_version
	`
	var newVersion int
	err := tx.QueryRow(ctx, query, id).Scan(&newVersion)
	if err != nil {
		return 0, fmt.Errorf("error incrementando token_version: %w", err)
	}
	return newVersion, nil
}

func (r *pgxUserRepository) GetUserWarehouses(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	return r.GetUserWarehousesWithTx(ctx, r.pool, userID)
}

func (r *pgxUserRepository) GetUserWarehousesWithTx(ctx context.Context, tx DBTX, userID uuid.UUID) ([]uuid.UUID, error) {
	query := `SELECT warehouse_id FROM user_warehouses WHERE user_id = $1`
	rows, err := tx.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("error consultando sedes del usuario: %w", err)
	}
	defer rows.Close()

	var warehouseIDs []uuid.UUID
	for rows.Next() {
		var wid uuid.UUID
		if err := rows.Scan(&wid); err != nil {
			return nil, err
		}
		warehouseIDs = append(warehouseIDs, wid)
	}
	return warehouseIDs, rows.Err()
}

func (r *pgxUserRepository) AssignUserWarehouses(ctx context.Context, userID uuid.UUID, warehouseIDs []uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, wid := range warehouseIDs {
		_, err := tx.Exec(ctx, `
			INSERT INTO user_warehouses (user_id, warehouse_id)
			VALUES ($1, $2)
			ON CONFLICT (user_id, warehouse_id) DO NOTHING
		`, userID, wid)
		if err != nil {
			return fmt.Errorf("error asignando sede %s: %w", wid, err)
		}
	}

	return tx.Commit(ctx)
}

func (r *pgxUserRepository) UpdateRole(ctx context.Context, id uuid.UUID, newRole string) error {
	query := `UPDATE users SET role_id = $2, updated_at = now() WHERE id = $1`
	_, err := r.pool.Exec(ctx, query, id, newRole)
	if err != nil {
		return fmt.Errorf("error actualizando rol de usuario: %w", err)
	}
	return nil
}

func (r *pgxUserRepository) ReplaceUserWarehouses(ctx context.Context, userID uuid.UUID, warehouseIDs []uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "DELETE FROM user_warehouses WHERE user_id = $1", userID); err != nil {
		return fmt.Errorf("error limpiando sedes previas del usuario: %w", err)
	}

	for _, wid := range warehouseIDs {
		if _, err := tx.Exec(ctx, "INSERT INTO user_warehouses (user_id, warehouse_id) VALUES ($1, $2)", userID, wid); err != nil {
			return fmt.Errorf("error insertando sede asignada %s: %w", wid, err)
		}
	}

	// Al cambiar sedes, incrementa token_version y revoca todas las sesiones activas
	if _, err := tx.Exec(ctx, `
		UPDATE users
		SET token_version = token_version + 1, updated_at = now()
		WHERE id = $1
	`, userID); err != nil {
		return fmt.Errorf("error incrementando token_version: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE refresh_tokens
		SET is_revoked = true
		WHERE user_id = $1 AND is_revoked = false
	`, userID); err != nil {
		return fmt.Errorf("error revocando refresh tokens: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *pgxUserRepository) ListUsersWithWarehouses(ctx context.Context) ([]domain.UserWithWarehouses, error) {
	queryUsers := `
		SELECT id, email, full_name, role_id, is_active, must_change_password, token_version, created_at, updated_at
		FROM users
		ORDER BY created_at ASC
	`
	rows, err := r.pool.Query(ctx, queryUsers)
	if err != nil {
		return nil, fmt.Errorf("error listando usuarios: %w", err)
	}
	defer rows.Close()

	var users []domain.UserWithWarehouses
	userMap := make(map[uuid.UUID]int)

	for rows.Next() {
		var u domain.UserWithWarehouses
		if err := rows.Scan(
			&u.ID, &u.Email, &u.FullName, &u.RoleID,
			&u.IsActive, &u.MustChangePassword, &u.TokenVersion,
			&u.CreatedAt, &u.UpdatedAt,
		); err != nil {
			return nil, err
		}
		u.Warehouses = []domain.Warehouse{}
		userMap[u.ID] = len(users)
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	queryUserWarehouses := `
		SELECT uw.user_id, w.id, w.code, w.name, w.address, w.is_main, w.is_active, w.created_at, w.updated_at
		FROM user_warehouses uw
		JOIN warehouses w ON uw.warehouse_id = w.id
		ORDER BY w.name ASC
	`
	uwRows, err := r.pool.Query(ctx, queryUserWarehouses)
	if err != nil {
		return nil, fmt.Errorf("error consultando sedes asignadas a usuarios: %w", err)
	}
	defer uwRows.Close()

	for uwRows.Next() {
		var uid uuid.UUID
		var w domain.Warehouse
		if err := uwRows.Scan(
			&uid, &w.ID, &w.Code, &w.Name, &w.Address, &w.IsMain, &w.IsActive, &w.CreatedAt, &w.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if idx, exists := userMap[uid]; exists {
			users[idx].Warehouses = append(users[idx].Warehouses, w)
		}
	}

	return users, uwRows.Err()
}

func (r *pgxUserRepository) UpdateUser(ctx context.Context, id uuid.UUID, fullName string, roleID string, isActive bool) error {
	query := `
		UPDATE users
		SET full_name = $2, role_id = $3, is_active = $4, updated_at = now()
		WHERE id = $1
	`
	_, err := r.pool.Exec(ctx, query, id, fullName, roleID, isActive)
	if err != nil {
		return fmt.Errorf("error actualizando usuario: %w", err)
	}
	return nil
}

func (r *pgxUserRepository) DeactivateWithLastOwnerCheck(ctx context.Context, id uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("error iniciando transaccion: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 1. Obtener usuario objetivo con bloqueo FOR UPDATE
	var roleID string
	var isActive bool
	err = tx.QueryRow(ctx, "SELECT role_id, is_active FROM users WHERE id = $1 FOR UPDATE", id).Scan(&roleID, &isActive)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.New(apperrors.CodeNotFound)
		}
		return fmt.Errorf("error bloqueando usuario: %w", err)
	}

	if !isActive {
		return nil // Ya inactivo, operacion idempotente
	}

	if roleID == "dueño" {
		// Bloquear todos los dueños activos para serializar la verificación de la regla del último dueño
		rows, err := tx.Query(ctx, "SELECT id FROM users WHERE role_id = 'dueño' AND is_active = true FOR UPDATE")
		if err != nil {
			return fmt.Errorf("error bloqueando dueños activos: %w", err)
		}
		var activeOwnerIDs []uuid.UUID
		for rows.Next() {
			var oid uuid.UUID
			if err := rows.Scan(&oid); err != nil {
				rows.Close()
				return err
			}
			activeOwnerIDs = append(activeOwnerIDs, oid)
		}
		rows.Close()

		if len(activeOwnerIDs) <= 1 {
			return apperrors.New(apperrors.CodeCannotDeactivateLastOwner)
		}
	}

	// 2. Desactivar e incrementar token_version para invalidar sesiones vigentes
	_, err = tx.Exec(ctx, `
		UPDATE users
		SET is_active = false, token_version = token_version + 1, updated_at = now()
		WHERE id = $1
	`, id)
	if err != nil {
		return fmt.Errorf("error desactivando usuario: %w", err)
	}

	// 3. Revocar refresh tokens activos
	_, err = tx.Exec(ctx, `
		UPDATE refresh_tokens
		SET is_revoked = true
		WHERE user_id = $1 AND is_revoked = false
	`, id)
	if err != nil {
		return fmt.Errorf("error revocando refresh tokens: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *pgxUserRepository) ActivateUser(ctx context.Context, id uuid.UUID) error {
	query := `
		UPDATE users
		SET is_active = true, token_version = token_version + 1, updated_at = now()
		WHERE id = $1
	`
	_, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("error activando usuario: %w", err)
	}
	return nil
}

func (r *pgxUserRepository) UpdateRoleWithLastOwnerCheck(ctx context.Context, id uuid.UUID, newRole string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("error iniciando transaccion: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentRole string
	var isActive bool
	err = tx.QueryRow(ctx, "SELECT role_id, is_active FROM users WHERE id = $1 FOR UPDATE", id).Scan(&currentRole, &isActive)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.New(apperrors.CodeNotFound)
		}
		return fmt.Errorf("error bloqueando usuario: %w", err)
	}

	if currentRole == newRole {
		return nil
	}

	if currentRole == "dueño" && newRole != "dueño" && isActive {
		rows, err := tx.Query(ctx, "SELECT id FROM users WHERE role_id = 'dueño' AND is_active = true FOR UPDATE")
		if err != nil {
			return fmt.Errorf("error bloqueando dueños activos: %w", err)
		}
		var activeOwnerIDs []uuid.UUID
		for rows.Next() {
			var oid uuid.UUID
			if err := rows.Scan(&oid); err != nil {
				rows.Close()
				return err
			}
			activeOwnerIDs = append(activeOwnerIDs, oid)
		}
		rows.Close()

		if len(activeOwnerIDs) <= 1 {
			return apperrors.New(apperrors.CodeCannotChangeRoleLastOwner)
		}
	}

	_, err = tx.Exec(ctx, `
		UPDATE users
		SET role_id = $2, token_version = token_version + 1, updated_at = now()
		WHERE id = $1
	`, id, newRole)
	if err != nil {
		return fmt.Errorf("error actualizando rol: %w", err)
	}

	_, err = tx.Exec(ctx, `
		UPDATE refresh_tokens
		SET is_revoked = true
		WHERE user_id = $1 AND is_revoked = false
	`, id)
	if err != nil {
		return fmt.Errorf("error revocando refresh tokens: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *pgxUserRepository) ResetPassword(ctx context.Context, id uuid.UUID, newHash string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("error iniciando transaccion: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		UPDATE users
		SET password_hash = $2, must_change_password = true, token_version = token_version + 1, updated_at = now()
		WHERE id = $1
	`, id, newHash)
	if err != nil {
		return fmt.Errorf("error reseteando contrasena: %w", err)
	}

	_, err = tx.Exec(ctx, `
		UPDATE refresh_tokens
		SET is_revoked = true
		WHERE user_id = $1 AND is_revoked = false
	`, id)
	if err != nil {
		return fmt.Errorf("error revocando refresh tokens: %w", err)
	}

	return tx.Commit(ctx)
}

// =============================================================================
// WarehouseRepository
// =============================================================================

type WarehouseRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Warehouse, error)
	ListActive(ctx context.Context) ([]domain.Warehouse, error)
	ListAll(ctx context.Context) ([]domain.Warehouse, error)
	Create(ctx context.Context, w *domain.Warehouse) error
	Update(ctx context.Context, id uuid.UUID, name string, address string, isActive bool) error
}

type pgxWarehouseRepository struct {
	pool *pgxpool.Pool
}

func NewWarehouseRepository(pool *pgxpool.Pool) WarehouseRepository {
	return &pgxWarehouseRepository{pool: pool}
}

func (r *pgxWarehouseRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Warehouse, error) {
	query := `
		SELECT id, code, name, address, is_main, is_active, created_at, updated_at
		FROM warehouses
		WHERE id = $1
	`
	var w domain.Warehouse
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&w.ID, &w.Code, &w.Name, &w.Address, &w.IsMain, &w.IsActive, &w.CreatedAt, &w.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("error obteniendo sede por id: %w", err)
	}
	return &w, nil
}

func (r *pgxWarehouseRepository) ListActive(ctx context.Context) ([]domain.Warehouse, error) {
	query := `
		SELECT id, code, name, address, is_main, is_active, created_at, updated_at
		FROM warehouses
		WHERE is_active = true
		ORDER BY is_main DESC, name ASC
	`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("error listando sedes activas: %w", err)
	}
	defer rows.Close()

	var list []domain.Warehouse
	for rows.Next() {
		var w domain.Warehouse
		if err := rows.Scan(&w.ID, &w.Code, &w.Name, &w.Address, &w.IsMain, &w.IsActive, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, w)
	}
	return list, rows.Err()
}

func (r *pgxWarehouseRepository) Create(ctx context.Context, w *domain.Warehouse) error {
	if w.ID == uuid.Nil {
		w.ID = uuid.New()
	}
	query := `
		INSERT INTO warehouses (id, code, name, address, is_main, is_active)
		VALUES ($1, $2, $3, $4, $5, $6)
	`
	_, err := r.pool.Exec(ctx, query, w.ID, w.Code, w.Name, w.Address, w.IsMain, w.IsActive)
	if err != nil {
		return fmt.Errorf("error insertando sede: %w", err)
	}
	return nil
}

func (r *pgxWarehouseRepository) ListAll(ctx context.Context) ([]domain.Warehouse, error) {
	query := `
		SELECT id, code, name, address, is_main, is_active, created_at, updated_at
		FROM warehouses
		ORDER BY is_main DESC, name ASC
	`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("error listando todas las sedes: %w", err)
	}
	defer rows.Close()

	var list []domain.Warehouse
	for rows.Next() {
		var w domain.Warehouse
		if err := rows.Scan(&w.ID, &w.Code, &w.Name, &w.Address, &w.IsMain, &w.IsActive, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, w)
	}
	return list, rows.Err()
}

func (r *pgxWarehouseRepository) Update(ctx context.Context, id uuid.UUID, name string, address string, isActive bool) error {
	query := `
		UPDATE warehouses
		SET name = $2, address = $3, is_active = $4, updated_at = now()
		WHERE id = $1
	`
	_, err := r.pool.Exec(ctx, query, id, name, address, isActive)
	if err != nil {
		return fmt.Errorf("error actualizando sede: %w", err)
	}
	return nil
}

// =============================================================================
// RefreshTokenRepository
// =============================================================================

type RefreshTokenRepository interface {
	Create(ctx context.Context, token *domain.RefreshToken) error
	CreateWithTx(ctx context.Context, tx DBTX, token *domain.RefreshToken) error
	GetByHashForUpdate(ctx context.Context, tx DBTX, tokenHash string) (*domain.RefreshToken, error)
	MarkUsedWithTx(ctx context.Context, tx DBTX, id uuid.UUID, usedAt time.Time) error
	RevokeFamily(ctx context.Context, familyID uuid.UUID) error
	RevokeFamilyWithTx(ctx context.Context, tx DBTX, familyID uuid.UUID) error
	RevokeAllForUser(ctx context.Context, userID uuid.UUID) error
	RevokeAllForUserWithTx(ctx context.Context, tx DBTX, userID uuid.UUID) error
	GetLatestActiveChildInFamily(ctx context.Context, tx DBTX, familyID uuid.UUID) (*domain.RefreshToken, error)
	RevokeFamilyByTokenHash(ctx context.Context, tokenHash string) error
}

type pgxRefreshTokenRepository struct {
	pool *pgxpool.Pool
}

func NewRefreshTokenRepository(pool *pgxpool.Pool) RefreshTokenRepository {
	return &pgxRefreshTokenRepository{pool: pool}
}

func (r *pgxRefreshTokenRepository) Create(ctx context.Context, token *domain.RefreshToken) error {
	return r.CreateWithTx(ctx, r.pool, token)
}

func (r *pgxRefreshTokenRepository) CreateWithTx(ctx context.Context, tx DBTX, token *domain.RefreshToken) error {
	if token.ID == uuid.Nil {
		token.ID = uuid.New()
	}
	query := `
		INSERT INTO refresh_tokens (id, family_id, user_id, token_hash, is_used, is_revoked, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	_, err := tx.Exec(
		ctx, query,
		token.ID, token.FamilyID, token.UserID, token.TokenHash,
		token.IsUsed, token.IsRevoked, token.ExpiresAt,
	)
	if err != nil {
		return fmt.Errorf("error guardando refresh token: %w", err)
	}
	return nil
}

func (r *pgxRefreshTokenRepository) GetByHashForUpdate(ctx context.Context, tx DBTX, tokenHash string) (*domain.RefreshToken, error) {
	query := `
		SELECT id, family_id, user_id, token_hash, is_used, is_revoked, expires_at, created_at, used_at
		FROM refresh_tokens
		WHERE token_hash = $1
		FOR UPDATE
	`
	var t domain.RefreshToken
	err := tx.QueryRow(ctx, query, tokenHash).Scan(
		&t.ID, &t.FamilyID, &t.UserID, &t.TokenHash,
		&t.IsUsed, &t.IsRevoked, &t.ExpiresAt, &t.CreatedAt, &t.UsedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("error obteniendo refresh token con lock: %w", err)
	}
	return &t, nil
}

func (r *pgxRefreshTokenRepository) MarkUsedWithTx(ctx context.Context, tx DBTX, id uuid.UUID, usedAt time.Time) error {
	query := `
		UPDATE refresh_tokens
		SET is_used = true, used_at = $2
		WHERE id = $1
	`
	_, err := tx.Exec(ctx, query, id, usedAt)
	if err != nil {
		return fmt.Errorf("error marcando refresh token como usado: %w", err)
	}
	return nil
}

func (r *pgxRefreshTokenRepository) RevokeFamily(ctx context.Context, familyID uuid.UUID) error {
	return r.RevokeFamilyWithTx(ctx, r.pool, familyID)
}

func (r *pgxRefreshTokenRepository) RevokeFamilyWithTx(ctx context.Context, tx DBTX, familyID uuid.UUID) error {
	query := `
		UPDATE refresh_tokens
		SET is_revoked = true
		WHERE family_id = $1
	`
	_, err := tx.Exec(ctx, query, familyID)
	if err != nil {
		return fmt.Errorf("error revocando familia de tokens: %w", err)
	}
	return nil
}

func (r *pgxRefreshTokenRepository) RevokeAllForUser(ctx context.Context, userID uuid.UUID) error {
	return r.RevokeAllForUserWithTx(ctx, r.pool, userID)
}

func (r *pgxRefreshTokenRepository) RevokeAllForUserWithTx(ctx context.Context, tx DBTX, userID uuid.UUID) error {
	query := `
		UPDATE refresh_tokens
		SET is_revoked = true
		WHERE user_id = $1 AND is_revoked = false
	`
	_, err := tx.Exec(ctx, query, userID)
	if err != nil {
		return fmt.Errorf("error revocando tokens del usuario: %w", err)
	}
	return nil
}

func (r *pgxRefreshTokenRepository) GetLatestActiveChildInFamily(ctx context.Context, tx DBTX, familyID uuid.UUID) (*domain.RefreshToken, error) {
	query := `
		SELECT id, family_id, user_id, token_hash, is_used, is_revoked, expires_at, created_at, used_at
		FROM refresh_tokens
		WHERE family_id = $1 AND is_revoked = false
		ORDER BY created_at DESC
		LIMIT 1
	`
	var t domain.RefreshToken
	err := tx.QueryRow(ctx, query, familyID).Scan(
		&t.ID, &t.FamilyID, &t.UserID, &t.TokenHash,
		&t.IsUsed, &t.IsRevoked, &t.ExpiresAt, &t.CreatedAt, &t.UsedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("error obteniendo token hijo activo: %w", err)
	}
	return &t, nil
}

func (r *pgxRefreshTokenRepository) RevokeFamilyByTokenHash(
	ctx context.Context,
	tokenHash string,
) error {
	const query = `
        UPDATE refresh_tokens
        SET is_revoked = TRUE
        WHERE family_id = (
            SELECT family_id
            FROM refresh_tokens
            WHERE token_hash = $1
            LIMIT 1
        )
        AND is_revoked = FALSE
    `

	_, err := r.pool.Exec(ctx, query, tokenHash)
	if err != nil {
		return fmt.Errorf("revoke refresh token family by hash: %w", err)
	}

	return nil
}
