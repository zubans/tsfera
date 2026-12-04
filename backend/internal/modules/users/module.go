package users

import (
	"context"
	"io/fs"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/zubans/tsfera/backend/pkg/platform"
)

// Module объединяет сервис, HTTP-хэндлеры и контракт platform.Module для подсистемы пользователей.
type Module struct {
	Service *Service
	Repo    Repository
	Handler *Handler
}

func NewModule(repo Repository, logger *slog.Logger, sessionTTL time.Duration) *Module {
	svc := NewService(repo, sessionTTL)
	return &Module{
		Service: svc,
		Repo:    repo,
		Handler: NewHandler(svc, logger),
	}
}

func (m *Module) Name() string                          { return "users" }
func (m *Module) Migrations() fs.FS                     { return migrationsFS }
func (m *Module) MountHTTP(r chi.Router)                { m.Handler.Mount(r) }
func (m *Module) Workers() []platform.PeriodicJob       { return nil }
func (m *Module) Tools() []platform.ToolDefinition      { return nil }
func (m *Module) SearchSources() []platform.IndexSource { return nil }

func (m *Module) Permissions() []platform.PermissionDef {
	return platform.WithMigrationPermissions("admin", []platform.PermissionDef{
		{Key: "admin.model_access.manage", Group: "admin", Resource: "model_access", Action: "manage", Description: "Управление доступом к ИИ-моделям"},
		{Key: "admin.user.view", Group: "admin", Resource: "user", Action: "view", Description: "Просмотр пользователей"},
		{Key: "admin.user.create", Group: "admin", Resource: "user", Action: "create", Description: "Создание пользователей"},
		{Key: "admin.user.update", Group: "admin", Resource: "user", Action: "update", Description: "Редактирование пользователей"},
		{Key: "admin.user.change_password", Group: "admin", Resource: "user", Action: "change_password", Description: "Смена пароля пользователей"},
		{Key: "admin.user.without_subdivision", Group: "admin", Resource: "user", Action: "without_subdivision", Description: "Доступ ко всем подразделениям (сотрудники, календарь, отчёты)"},
		{Key: "admin.role.view", Group: "admin", Resource: "role", Action: "view", Description: "Просмотр ролей и прав"},
		{Key: "admin.role.update", Group: "admin", Resource: "role", Action: "update", Description: "Редактирование ролей"},
		{Key: "admin.role.delete", Group: "admin", Resource: "role", Action: "delete", Description: "Удаление ролей"},
	})
}

func (m *Module) SyncPermissions(ctx context.Context, all []platform.PermissionDef) error {
	return m.Repo.SyncPermissions(ctx, all)
}
