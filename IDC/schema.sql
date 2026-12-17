-- IDC 资源库：MySQL 8.0 / utf8mb4。idcd 启动时会自动建表，此文件供手工建库与审阅使用。
CREATE DATABASE IF NOT EXISTS netbar
  DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE netbar;

CREATE TABLE IF NOT EXISTS resources (
  id         VARCHAR(160) NOT NULL PRIMARY KEY,
  kind       VARCHAR(32)  NOT NULL COMMENT 'game/skin/i18n/oem/theme',
  name       VARCHAR(255) NOT NULL,
  lang       VARCHAR(32)  NOT NULL DEFAULT '',
  version    VARCHAR(64)  NOT NULL,
  hash       VARCHAR(64)  NOT NULL COMMENT '文件 SHA-256',
  size       BIGINT       NOT NULL,
  origin     VARCHAR(255) NOT NULL COMMENT '上传文件名',
  data       LONGBLOB     NOT NULL COMMENT '资源字节，演示版直接入库；生产建议改为对象存储地址',
  created_at TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX idx_kind (kind),
  INDEX idx_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
