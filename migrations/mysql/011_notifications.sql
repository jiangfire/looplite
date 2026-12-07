-- 011_notifications.sql (mysql)
--
-- A-MENTIONS: the inbox for @mentions inside work order comments. One row
-- per (comment, recipient); the card ruling keeps the table minimal — no
-- channels, no deletion, read_at is the only state the recipient flips.
-- The script is idempotent and only adds the new table and its index; it
-- writes no rows. It matches the sqlite script column for column.
CREATE TABLE IF NOT EXISTS `notifications` (
  `id` varchar(64) NOT NULL,
  `recipient` varchar(128) NOT NULL,
  `work_order_id` varchar(64) NOT NULL,
  `comment_id` varchar(64) NOT NULL,
  `read_at` datetime(3) NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_notifications_recipient` (`recipient`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
