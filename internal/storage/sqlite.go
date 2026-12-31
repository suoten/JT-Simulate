package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/suoten/jt-simulate/internal/logger"
	"github.com/suoten/jt-simulate/internal/simulator/base"

	// F2（ROADMAP P1）：免 CGO 的 SQLite 驱动，交叉编译不受影响
	_ "modernc.org/sqlite"
)

// SQLiteStorage SQLite 持久化存储（storage.type=sqlite 时启用）。
//
// 设计要点：
//   - 每台设备整条记录以 JSON blob 存储于 data 列（向前兼容，新增字段零迁移）；
//   - SaveDevices 为「全量同步」语义：事务内 upsert 全部设备并删除列表中不存在的行，
//     与 JSONStorage 的整文件覆盖行为保持一致；
//   - WAL + busy_timeout，配合 MaxOpenConns(1) 规避 SQLITE_BUSY。
type SQLiteStorage struct {
	db *sql.DB
}

// NewSQLiteStorage 打开（必要时创建）SQLite 存储文件
func NewSQLiteStorage(path string) (*SQLiteStorage, error) {
	if path == "" {
		path = "data/devices.db"
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", path, err)
	}
	// 单连接串行化 + WAL：设备量级（万级）下读写均走索引，且无 SQLITE_BUSY
	db.SetMaxOpenConns(1)
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA synchronous=NORMAL",
	} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("sqlite pragma: %w", err)
		}
	}
	st := &SQLiteStorage{db: db}
	if err := st.ensureSchema(); err != nil {
		db.Close()
		return nil, err
	}
	return st, nil
}

func (s *SQLiteStorage) ensureSchema() error {
	const ddl = `
CREATE TABLE IF NOT EXISTS devices (
	id         TEXT PRIMARY KEY,
	data       TEXT NOT NULL,
	updated_at INTEGER NOT NULL
);`
	if _, err := s.db.Exec(ddl); err != nil {
		return fmt.Errorf("sqlite schema: %w", err)
	}
	// 兼容历史版本：旧库若无 updated_at 列则补齐（CREATE TABLE 已含，一般不会走到）
	if _, err := s.db.Exec(`ALTER TABLE devices ADD COLUMN updated_at INTEGER DEFAULT 0`); err != nil {
		// 列已存在会报错，忽略
	}
	return nil
}

// SaveDevices 全量同步设备列表（事务：upsert + 删除多余行）
func (s *SQLiteStorage) SaveDevices(devices []*base.DeviceConfig) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("sqlite begin: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	now := time.Now().Unix()
	ids := make([]string, 0, len(devices))
	for _, dev := range devices {
		if dev == nil || dev.ID == "" {
			continue
		}
		blob, jerr := json.Marshal(dev)
		if jerr != nil {
			return fmt.Errorf("marshal device %s: %w", dev.ID, jerr)
		}
		if _, err = tx.Exec(
			`INSERT INTO devices(id, data, updated_at) VALUES(?,?,?)
			 ON CONFLICT(id) DO UPDATE SET data=excluded.data, updated_at=excluded.updated_at`,
			dev.ID, string(blob), now); err != nil {
			return fmt.Errorf("sqlite upsert %s: %w", dev.ID, err)
		}
		ids = append(ids, dev.ID)
	}

	// 删除列表中已不存在的设备（与 JSON 整文件覆盖语义对齐）
	if len(ids) == 0 {
		if _, err = tx.Exec(`DELETE FROM devices`); err != nil {
			return fmt.Errorf("sqlite clear: %w", err)
		}
	} else {
		args := make([]any, len(ids))
		placeholders := ""
		for i, id := range ids {
			if i > 0 {
				placeholders += ","
			}
			placeholders += "?"
			args[i] = id
		}
		if _, err = tx.Exec(
			fmt.Sprintf(`DELETE FROM devices WHERE id NOT IN (%s)`, placeholders),
			args...); err != nil {
			return fmt.Errorf("sqlite prune: %w", err)
		}
	}

	return tx.Commit()
}

// LoadDevices 加载全部设备（按 ID 排序，行为与 JSON 版一致）
func (s *SQLiteStorage) LoadDevices() ([]*base.DeviceConfig, error) {
	rows, err := s.db.Query(`SELECT data FROM devices ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("sqlite query: %w", err)
	}
	defer rows.Close()

	var devices []*base.DeviceConfig
	for rows.Next() {
		var blob string
		if err := rows.Scan(&blob); err != nil {
			return nil, fmt.Errorf("sqlite scan: %w", err)
		}
		var dev base.DeviceConfig
		if err := json.Unmarshal([]byte(blob), &dev); err != nil {
			// 单条损坏不拖垮整体：留日志跳过
			logger.Warn("SQLite 设备记录解析失败，已跳过", "error", err)
			continue
		}
		d := dev
		devices = append(devices, &d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite rows: %w", err)
	}
	return devices, nil
}

// Clear 清空设备表
func (s *SQLiteStorage) Clear() error {
	_, err := s.db.Exec(`DELETE FROM devices`)
	if err != nil {
		return fmt.Errorf("sqlite clear: %w", err)
	}
	return nil
}

// Close 关闭数据库连接（服务优雅退出时调用）
func (s *SQLiteStorage) Close() error { return s.db.Close() }

// Open 按 storage.type 创建存储实例（工厂）。
// 支持 "json"（默认）、"sqlite"、"memory"。
func Open(storageType, path string) (Storage, func() error, error) {
	noopClose := func() error { return nil }
	switch storageType {
	case "sqlite", "sqlite3", "db":
		if path == "" {
			path = "data/devices.db"
		}
		st, err := NewSQLiteStorage(path)
		if err != nil {
			return nil, noopClose, err
		}
		return st, st.Close, nil
	case "memory", "":
		// 空类型与 memory 均回退 JSON：保证默认行为与旧版本一致
		return New(path), noopClose, nil
	case "json":
		return New(path), noopClose, nil
	default:
		return nil, noopClose, fmt.Errorf("未知存储类型: %s（支持 json/sqlite/memory）", storageType)
	}
}
