-- Выдаём права задачника ролям, которые уже работают с задачами обзвона, чтобы после обновления
-- задачник был доступен не только суперадминистратору. Права заводятся здесь заранее: реестр прав
-- синхронизируется после миграций и затем обновит их названия и разделы.
DO $$
BEGIN
    IF to_regclass('users_permissions') IS NULL OR to_regclass('users_role_permissions') IS NULL THEN
        RETURN;
    END IF;

    INSERT INTO users_permissions (key, grp, resource, action, description) VALUES
        ('crm.assignment.view', 'Задачи', 'assignment', 'view', 'Задачник: журнал своих задач и работа с ними'),
        ('crm.assignment.create', 'Задачи', 'assignment', 'create', 'Задачник: постановка задач себе и коллегам'),
        ('crm.assignment.view_all', 'Задачи', 'assignment', 'view_all', 'Задачник: журнал задач всех сотрудников'),
        ('crm.assignment.manage', 'Задачи', 'assignment', 'manage', 'Задачник: редактирование, переназначение и удаление любых задач')
    ON CONFLICT (key) DO NOTHING;

    INSERT INTO users_role_permissions (role_name, permission_key)
    SELECT rp.role_name, m.assignment_key
    FROM users_role_permissions rp
    JOIN (VALUES
        ('crm.task.view', 'crm.assignment.view'),
        ('crm.task.create', 'crm.assignment.view'),
        ('crm.task.create', 'crm.assignment.create'),
        ('crm.task.update', 'crm.assignment.view'),
        ('crm.task.update', 'crm.assignment.view_all'),
        ('crm.task.update', 'crm.assignment.manage')
    ) AS m(task_key, assignment_key) ON m.task_key = rp.permission_key
    ON CONFLICT DO NOTHING;
END $$;
