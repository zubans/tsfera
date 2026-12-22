ALTER TABLE crm_applications ADD COLUMN IF NOT EXISTS estimate JSONB;

INSERT INTO crm_app_settings (key, name, data)
VALUES ('app.estimate', 'Прайс и выезд', '{"enabled":false,"prices":{},"fixed":0,"travel":false,"round_trip":false,"charge_fuel":true,"offices":[]}')
ON CONFLICT (key) DO NOTHING;
