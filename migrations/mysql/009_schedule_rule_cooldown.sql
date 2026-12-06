-- 009_schedule_rule_cooldown.sql (MySQL)
-- Applies to: service at 008+ (A5). Adds the cooldown bookkeeping column to
-- schedule_rules: the moment a rule last generated a work order. The spacing
-- itself is a code constant (ScheduleCooldown, 7 days); the column only
-- records the last fire, so the window survives restarts. Existing rows get
-- NULL: their first fire after the upgrade is not held back.
ALTER TABLE schedule_rules ADD COLUMN last_fired_at datetime(3) NULL AFTER `updated_at`;
