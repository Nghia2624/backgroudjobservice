package usecases

import (
	"context"
	"errors"
	"fmt"

	"background-job-service/internal/domain/entities"
	"background-job-service/internal/domain/repositories"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// UserUseCase - Application use case cho user management operations
// Chứa business logic cho user authentication, registration, và profile management
// Tích hợp với UserRepository và RoleRepository để data access
type UserUseCase struct {
	userRepo repositories.UserRepository // Repository để truy cập user data
	roleRepo repositories.RoleRepository // Repository để truy cập role data
}

// NewUserUseCase - Constructor để tạo UserUseCase mới
// Inject dependencies: UserRepository và RoleRepository
func NewUserUseCase(userRepo repositories.UserRepository, roleRepo repositories.RoleRepository) *UserUseCase {
	return &UserUseCase{
		userRepo: userRepo,
		roleRepo: roleRepo,
	}
}

// CreateUser - Tạo user mới với validation và password hashing
// Luồng xử lý:
// 1. Validate username uniqueness
// 2. Validate email uniqueness
// 3. Verify role existence
// 4. Hash password với bcrypt
// 5. Generate UUID và create user
func (uc *UserUseCase) CreateUser(ctx context.Context, user *entities.User) error {
	// Kiểm tra username đã tồn tại chưa
	existingUser, _ := uc.userRepo.GetByUsername(ctx, user.Username)
	if existingUser != nil {
		return errors.New("username already exists")
	}

	// Kiểm tra email đã tồn tại chưa
	existingUser, _ = uc.userRepo.GetByEmail(ctx, user.Email)
	if existingUser != nil {
		return errors.New("email already exists")
	}

	// Verify role ID có tồn tại không
	_, err := uc.roleRepo.GetByID(ctx, user.RoleID)
	if err != nil {
		return errors.New("invalid role ID")
	}

	// Hash password với bcrypt (cost = 10)
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}
	user.Password = string(hashedPassword)

	return uc.userRepo.Create(ctx, user)
}

func (uc *UserUseCase) GetUser(ctx context.Context, id uuid.UUID) (*entities.User, error) {
	return uc.userRepo.GetByID(ctx, id)
}

func (uc *UserUseCase) UpdateUser(ctx context.Context, user *entities.User) error {
	// Check if user exists
	existingUser, err := uc.userRepo.GetByID(ctx, user.ID)
	if err != nil {
		return errors.New("user not found")
	}

	// Check if username is taken by another user
	if user.Username != existingUser.Username {
		userByUsername, _ := uc.userRepo.GetByUsername(ctx, user.Username)
		if userByUsername != nil && userByUsername.ID != user.ID {
			return errors.New("username already exists")
		}
	}

	// Check if email is taken by another user
	if user.Email != existingUser.Email {
		userByEmail, _ := uc.userRepo.GetByEmail(ctx, user.Email)
		if userByEmail != nil && userByEmail.ID != user.ID {
			return errors.New("email already exists")
		}
	}

	// Verify role exists if role is being changed
	if user.RoleID != existingUser.RoleID {
		_, err := uc.roleRepo.GetByID(ctx, user.RoleID)
		if err != nil {
			return errors.New("invalid role ID")
		}
	}

	// Hash password if it's being changed
	if user.Password != "" && user.Password != existingUser.Password {
		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("failed to hash password: %w", err)
		}
		user.Password = string(hashedPassword)
	} else {
		// Keep existing password if not changing
		user.Password = existingUser.Password
	}

	return uc.userRepo.Update(ctx, user)
}

func (uc *UserUseCase) DeleteUser(ctx context.Context, id uuid.UUID) error {
	// Check if user exists
	_, err := uc.userRepo.GetByID(ctx, id)
	if err != nil {
		return errors.New("user not found")
	}

	return uc.userRepo.Delete(ctx, id)
}

func (uc *UserUseCase) ListUsers(ctx context.Context, search string, limit, offset int) ([]*entities.User, int64, error) {
	if search != "" {
		return uc.userRepo.Search(ctx, search, limit, offset)
	}
	return uc.userRepo.List(ctx, limit, offset)
}

func (uc *UserUseCase) AuthenticateUser(ctx context.Context, username, password string) (*entities.User, error) {
	user, err := uc.userRepo.GetByUsername(ctx, username)
	if err != nil {
		return nil, errors.New("invalid credentials")
	}

	if !user.IsActive {
		return nil, errors.New("user account is disabled")
	}

	err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password))
	if err != nil {
		return nil, errors.New("invalid credentials")
	}

	return user, nil
}

// Role management methods
func (uc *UserUseCase) CreateRole(ctx context.Context, role *entities.Role) error {
	// Check if role name already exists
	existingRole, _ := uc.roleRepo.GetByName(ctx, role.Name)
	if existingRole != nil {
		return errors.New("role name already exists")
	}

	return uc.roleRepo.Create(ctx, role)
}

func (uc *UserUseCase) GetRole(ctx context.Context, id uuid.UUID) (*entities.Role, error) {
	return uc.roleRepo.GetByID(ctx, id)
}

func (uc *UserUseCase) UpdateRole(ctx context.Context, role *entities.Role) error {
	// Check if role exists
	existingRole, err := uc.roleRepo.GetByID(ctx, role.ID)
	if err != nil {
		return errors.New("role not found")
	}

	// Check if role name is taken by another role
	if role.Name != existingRole.Name {
		roleByName, _ := uc.roleRepo.GetByName(ctx, role.Name)
		if roleByName != nil && roleByName.ID != role.ID {
			return errors.New("role name already exists")
		}
	}

	return uc.roleRepo.Update(ctx, role)
}

func (uc *UserUseCase) DeleteRole(ctx context.Context, id uuid.UUID) error {
	// Check if role exists
	_, err := uc.roleRepo.GetByID(ctx, id)
	if err != nil {
		return errors.New("role not found")
	}

	// Check if role is being used by users
	users, _, err := uc.userRepo.List(ctx, 1, 0)
	if err == nil {
		for _, user := range users {
			if user.RoleID == id {
				return errors.New("cannot delete role that is assigned to users")
			}
		}
	}

	return uc.roleRepo.Delete(ctx, id)
}

func (uc *UserUseCase) ListRoles(ctx context.Context) ([]*entities.Role, error) {
	return uc.roleRepo.List(ctx)
}
