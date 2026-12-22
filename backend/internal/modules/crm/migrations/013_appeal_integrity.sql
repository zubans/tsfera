-- Unprocessed history must not turn into an outbound callback campaign.
ALTER TABLE crm_calls ALTER COLUMN triage_status SET DEFAULT 'none';
UPDATE crm_calls SET triage_status='none' WHERE triage_status='pending'
 AND (direction NOT IN ('in','inbound') OR status<>'missed' OR answer_time IS NOT NULL OR ended_at IS NULL);
CREATE OR REPLACE FUNCTION crm_classify_call() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.triage_status IN ('none','pending') THEN
 NEW.triage_status := CASE WHEN NEW.direction IN ('in','inbound') AND NEW.status='missed'
 AND NEW.answer_time IS NULL AND NEW.ended_at IS NOT NULL THEN 'pending' ELSE 'none' END;
 END IF;
 NEW.entry_id:=COALESCE(NULLIF(NEW.raw_payload->>'entry_id',''),NEW.entry_id);
 RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS crm_call_classification ON crm_calls;
CREATE TRIGGER crm_call_classification BEFORE INSERT OR UPDATE OF status,direction,answer_time,ended_at,raw_payload
ON crm_calls FOR EACH ROW EXECUTE FUNCTION crm_classify_call();

-- Serialize application/act changes with closing the parent. Validate at commit,
-- after the service has completed the application in the same transaction.
CREATE OR REPLACE FUNCTION crm_check_appeal_completion() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE ids bigint[]; target bigint; a record;
BEGIN
 IF TG_TABLE_NAME='crm_applications' THEN
 ids:=ARRAY[OLD.appeal_id,NEW.appeal_id];
 IF OLD.appeal_id IS DISTINCT FROM NEW.appeal_id THEN target:=NEW.appeal_id; END IF;
 ELSE
 SELECT array_agg(appeal_id) INTO ids FROM crm_applications WHERE id IN (OLD.application_id,NEW.application_id);
 END IF;
 FOR a IN SELECT id,status,outcome FROM crm_appeals WHERE id=ANY(ids) AND NOT deleted ORDER BY id FOR UPDATE LOOP
 IF a.status='closed' AND (
 COALESCE(target=a.id,false)
 OR (a.outcome='completed' AND (
 EXISTS(SELECT 1 FROM crm_applications x WHERE x.appeal_id=a.id AND NOT x.deleted AND NOT x.is_complete AND x.status<>4)
 OR NOT EXISTS(SELECT 1 FROM crm_applications x JOIN crm_certificates c ON c.application_id=x.id
 WHERE x.appeal_id=a.id AND NOT x.deleted AND NOT c.deleted AND c.status=2)))) THEN
 RAISE EXCEPTION 'Сначала переоткройте обращение %',a.id USING ERRCODE='23514';
 END IF;
 END LOOP;
 RETURN NULL;
END $$;
DROP TRIGGER IF EXISTS crm_check_application_parent ON crm_applications;
CREATE CONSTRAINT TRIGGER crm_check_application_parent AFTER INSERT OR UPDATE OR DELETE ON crm_applications
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION crm_check_appeal_completion();
DROP TRIGGER IF EXISTS crm_check_certificate_parent ON crm_certificates;
CREATE CONSTRAINT TRIGGER crm_check_certificate_parent AFTER INSERT OR UPDATE OR DELETE ON crm_certificates
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION crm_check_appeal_completion();

CREATE TABLE IF NOT EXISTS crm_application_intake (
 id bigserial PRIMARY KEY,
 subdivision_id bigint REFERENCES crm_subdivisions(id),
 created_by bigint NOT NULL,
 request_key text NOT NULL,
 payload jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 application_id bigint REFERENCES crm_applications(id),
 UNIQUE(created_by,request_key)
);
CREATE INDEX IF NOT EXISTS crm_application_intake_pending ON crm_application_intake(subdivision_id,id) WHERE application_id IS NULL;
