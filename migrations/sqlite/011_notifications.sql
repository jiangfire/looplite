-- 011_notifications.sql (sqlite)
--
-- A-MENTIONS: the inbox for @mentions inside work order comments. One row
-- per (comment, recipient); the card ruling keeps the table minimal — no
-- channels, no deletion, read_at is the only state the recipient flips.
-- The script is idempotent and only adds the new table and its index; it
-- writes no rows.
CREATE TABLE IF NOT EXISTS `notifications` (
  `id` text,
  `recipient` text,
  `work_order_id` text,
  `comment_id` text,
  `read_at` datetime,
  `created_at` datetime,
  PRIMARY KEY (`id`)
);

CREATE INDEX IF NOT EXISTS `idx_notifications_recipient` ON `notifications`(`recipient`);
