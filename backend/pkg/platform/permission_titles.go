package platform

import "strings"

// permissionSections задаёт разделы редактора ролей. Право попадает в первый раздел,
// префикс которого совпадает с его ключом, поэтому более узкие префиксы идут раньше.
var permissionSections = []struct {
	Title    string
	Prefixes []string
}{
	{"Календарь и расписание", []string{"crm.calendar."}},
	{"Заявки", []string{"crm.application."}},
	{"Акты", []string{"crm.certificate."}},
	{"Контрагенты и адреса", []string{"crm.contractor.", "crm.address."}},
	{"Договоры ТО", []string{"crm.contract."}},
	{"Задачи", []string{"crm.assignment.", "crm.task.", "crm.pool."}},
	{"Звонки", []string{"crm.call.", "crm.miss_call.", "crm.sip."}},
	{"Отчёты и аналитика", []string{"crm.report.", "crm.analytic.", "crm.analytic_question."}},
	{"Табель и план", []string{"crm.timesheet.", "crm.plan."}},
	{"Справочники и администрирование", []string{"crm.", "admin."}},
	{"Документация", []string{"docs."}},
	{"ИИ и чат", []string{"ai.", "chat."}},
}

// PermissionSection возвращает раздел редактора ролей для ключа права; для прав внешних модулей — пустую строку.
func PermissionSection(key string) string {
	for _, s := range permissionSections {
		for _, p := range s.Prefixes {
			if strings.HasPrefix(key, p) {
				return s.Title
			}
		}
	}
	return ""
}

// permissionTitles — русские названия прав, которые модуль не описал сам
// (в основном пришедшие из карты прав legacy-системы).
var permissionTitles = map[string]string{
	"admin.user.delete":     "Удаление пользователей",
	"admin.role.create":     "Создание ролей",
	"crm.calendar.view":     "Просмотр календаря заявок",
	"crm.notification.view": "Просмотр уведомлений",
	"crm.system.view":       "Просмотр системной информации",

	"crm.application.close":          "Закрытие заявок",
	"crm.application.rating":         "Оценка выполненных заявок",
	"crm.application.update_comment": "Изменение комментария к заявке",

	"crm.certificate.export":          "Выгрузка актов",
	"crm.certificate.update_executor": "Смена исполнителя в акте",
	"crm.certificate.update_any":      "Редактирование и создание актов любых исполнителей",
	"crm.certificate.view_any":        "Просмотр актов любых исполнителей",

	"crm.contractor.view_restricted": "Просмотр контрагентов с ограниченным доступом",
	"crm.contract.export":            "Выгрузка договоров ТО",

	"crm.task.execute": "Обзвон: выполнение задач (отметка результата звонка)",
	"crm.pool.view":    "Просмотр настроек пула задач",
	"crm.pool.update":  "Изменение настроек пула задач",

	"crm.call.export":    "Выгрузка истории звонков",
	"crm.miss_call.view": "Просмотр пула пропущенных звонков",
	"crm.sip.view":       "Просмотр SIP-аккаунтов",
	"crm.sip.create":     "Создание SIP-аккаунтов",
	"crm.sip.update":     "Редактирование SIP-аккаунтов",
	"crm.sip.delete":     "Удаление SIP-аккаунтов",

	"crm.report.sum_executor.view":                           "Отчёт «Суммы по исполнителям»",
	"crm.report.sum_executor.allow_select_subdivision":       "Отчёт «Суммы по исполнителям»: все подразделения",
	"crm.report.sum_subdivision.view":                        "Отчёт «Суммы по подразделениям»",
	"crm.report.sum_subdivision.allow_select_subdivision":    "Отчёт «Суммы по подразделениям»: все подразделения",
	"crm.report.amount_spare_parts.view":                     "Отчёт «Запчасти»",
	"crm.report.amount_spare_parts.allow_select_subdivision": "Отчёт «Запчасти»: все подразделения",
	"crm.report.engineers.view":                              "Отчёт по инженерам",
	"crm.report.engineers.allow_select_subdivision":          "Отчёт по инженерам: все подразделения",
	"crm.report.expired_tasks.view":                          "Отчёт «Просроченные задачи»",
	"crm.report.call_conversion.view":                        "Отчёт «Конверсия звонков»",
	"crm.report.contractors.view":                            "Отчёт по контрагентам",
	"crm.report.traffic_sources.view":                        "Отчёт «Источники трафика»",

	"crm.analytic.create":          "Создание анкет контроля качества",
	"crm.analytic.update":          "Редактирование анкет контроля качества",
	"crm.analytic.delete":          "Удаление анкет контроля качества",
	"crm.analytic_question.view":   "Просмотр вопросов анкет",
	"crm.analytic_question.create": "Создание вопросов анкет",
	"crm.analytic_question.update": "Редактирование вопросов анкет",
	"crm.analytic_question.delete": "Удаление вопросов анкет",

	"crm.equipment.update": "Редактирование моделей оборудования",
	"crm.equipment.delete": "Удаление моделей оборудования",

	"crm.ref.manufacturer.view":     "Справочник «Марки»: просмотр",
	"crm.ref.manufacturer.create":   "Справочник «Марки»: создание",
	"crm.ref.manufacturer.update":   "Справочник «Марки»: редактирование",
	"crm.ref.manufacturer.delete":   "Справочник «Марки»: удаление",
	"crm.ref.equipment_type.view":   "Справочник «Типы оборудования»: просмотр",
	"crm.ref.equipment_type.create": "Справочник «Типы оборудования»: создание",
	"crm.ref.equipment_type.update": "Справочник «Типы оборудования»: редактирование",
	"crm.ref.equipment_type.delete": "Справочник «Типы оборудования»: удаление",
	"crm.ref.work_type.view":        "Справочник «Виды работ»: просмотр",
	"crm.ref.work_type.create":      "Справочник «Виды работ»: создание",
	"crm.ref.work_type.update":      "Справочник «Виды работ»: редактирование",
	"crm.ref.work_type.delete":      "Справочник «Виды работ»: удаление",
	"crm.ref.special_note.view":     "Справочник «Особые отметки»: просмотр",
	"crm.ref.special_note.create":   "Справочник «Особые отметки»: создание",
	"crm.ref.special_note.update":   "Справочник «Особые отметки»: редактирование",
	"crm.ref.special_note.delete":   "Справочник «Особые отметки»: удаление",

	"crm.subdivision.create": "Создание подразделений",
	"crm.subdivision.update": "Редактирование подразделений",
	"crm.subdivision.delete": "Удаление подразделений",

	"crm.banner.view":   "Просмотр баннеров",
	"crm.banner.create": "Создание баннеров",
	"crm.banner.update": "Редактирование баннеров",
	"crm.banner.delete": "Удаление баннеров",

	"crm.traffic_source.view":   "Просмотр источников трафика",
	"crm.traffic_source.create": "Создание источников трафика",
	"crm.traffic_source.update": "Редактирование источников трафика",
	"crm.traffic_source.delete": "Удаление источников трафика",

	"crm.setting.view":   "Просмотр настроек CRM",
	"crm.setting.create": "Создание настроек CRM",
	"crm.setting.update": "Изменение настроек CRM",
	"crm.setting.delete": "Удаление настроек CRM",

	"admin.inventory.work_clothes.view":         "Инвентарь «Спецодежда»: просмотр",
	"admin.inventory.work_clothes.create":       "Инвентарь «Спецодежда»: создание",
	"admin.inventory.work_clothes.update":       "Инвентарь «Спецодежда»: редактирование",
	"admin.inventory.work_clothes.delete":       "Инвентарь «Спецодежда»: удаление",
	"admin.inventory.instrument.view":           "Инвентарь «Инструмент»: просмотр",
	"admin.inventory.instrument.create":         "Инвентарь «Инструмент»: создание",
	"admin.inventory.instrument.update":         "Инвентарь «Инструмент»: редактирование",
	"admin.inventory.instrument.delete":         "Инвентарь «Инструмент»: удаление",
	"admin.inventory.engineer_equipment.view":   "Инвентарь «Оборудование инженера»: просмотр",
	"admin.inventory.engineer_equipment.create": "Инвентарь «Оборудование инженера»: создание",
	"admin.inventory.engineer_equipment.update": "Инвентарь «Оборудование инженера»: редактирование",
	"admin.inventory.engineer_equipment.delete": "Инвентарь «Оборудование инженера»: удаление",
}

// LocalizePermissions раскладывает права по разделам редактора ролей и подставляет русские названия
// там, где модуль оставил в описании технический ключ.
func LocalizePermissions(defs []PermissionDef) []PermissionDef {
	out := make([]PermissionDef, len(defs))
	for i, d := range defs {
		// Права встраивающего проекта остаются в своей группе.
		if section := PermissionSection(d.Key); section != "" {
			d.Group = section
		}
		if title, ok := permissionTitles[d.Key]; ok && (d.Description == "" || d.Description == d.Key) {
			d.Description = title
		}
		out[i] = d
	}
	return out
}

// MissingPermissionTitles возвращает ключи, оставшиеся без русского названия; нужна тестам реестра.
func MissingPermissionTitles(defs []PermissionDef) []string {
	var out []string
	for _, d := range LocalizePermissions(defs) {
		if d.Description == "" || d.Description == d.Key {
			out = append(out, d.Key)
		}
	}
	return out
}
