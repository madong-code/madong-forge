CREATE TABLE IF NOT EXISTS `ai_space` (
  `id` BIGINT NOT NULL PRIMARY KEY,
  `tenant_id` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `user_type` VARCHAR(16) NOT NULL DEFAULT 'member',
  `user_id` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `visitor_id` VARCHAR(64) NOT NULL DEFAULT '',
  `name` VARCHAR(128) NOT NULL DEFAULT '我的空间',
  `description` VARCHAR(255) NOT NULL DEFAULT '',
  `icon` VARCHAR(32) NOT NULL DEFAULT '',
  `is_default` TINYINT NOT NULL DEFAULT 0,
  `sort` INT NOT NULL DEFAULT 0,
  `created_at` BIGINT NULL,
  `updated_at` BIGINT NULL,
  `deleted_at` BIGINT NULL,
  `created_by` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `updated_by` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  KEY `idx_ai_space_owner` (`tenant_id`, `user_type`, `user_id`, `deleted_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `ai_project` (
  `id` BIGINT NOT NULL PRIMARY KEY,
  `tenant_id` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `space_id` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `user_type` VARCHAR(16) NOT NULL DEFAULT 'member',
  `user_id` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `visitor_id` VARCHAR(64) NOT NULL DEFAULT '',
  `name` VARCHAR(128) NOT NULL DEFAULT '',
  `category` VARCHAR(32) NOT NULL DEFAULT 'project',
  `description` VARCHAR(500) NOT NULL DEFAULT '',
  `status` TINYINT NOT NULL DEFAULT 1,
  `sort` INT NOT NULL DEFAULT 0,
  `last_active_at` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `created_at` BIGINT NULL,
  `updated_at` BIGINT NULL,
  `deleted_at` BIGINT NULL,
  `created_by` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `updated_by` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  KEY `idx_ai_project_owner` (`space_id`, `user_type`, `user_id`, `deleted_at`),
  KEY `idx_ai_project_category_active` (`tenant_id`, `user_type`, `user_id`, `category`, `last_active_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `ai_artifact_version` (
  `id` BIGINT NOT NULL PRIMARY KEY,
  `tenant_id` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `file_id` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `version` INT NOT NULL DEFAULT 1,
  `path` VARCHAR(500) NOT NULL DEFAULT '',
  `size` INT NOT NULL DEFAULT 0,
  `sha256` VARCHAR(64) NOT NULL DEFAULT '',
  `change_note` VARCHAR(255) NOT NULL DEFAULT '',
  `source` VARCHAR(16) NOT NULL DEFAULT 'tool',
  `created_at` BIGINT NULL,
  `updated_at` BIGINT NULL,
  `created_by` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  UNIQUE KEY `uk_ai_aver_file_ver` (`file_id`, `version`),
  KEY `idx_ai_aver_file` (`file_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
