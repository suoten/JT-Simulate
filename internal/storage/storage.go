package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/suoten/jt-simulate/internal/logger"
	"github.com/suoten/jt-simulate/internal/simulator/base"
)

// Storage 设备配置持久化存储接口
type Storage interface {
	SaveDevices(devices []*base.DeviceConfig) error
	LoadDevices() ([]*base.DeviceConfig, error)
	Clear() error
}

// New 根据类型创建存储
func New(path string) *JSONStorage {
	if path == "" {
		path = "data/devices.json"
	}
	// 确保目录存在
	dir := filepath.Dir(path)
	if dir != "" {
		os.MkdirAll(dir, 0755)
	}
	return &JSONStorage{path: path}
}

// JSONStorage JSON 文件持久化（原子写入 + 备份轮转）
//
// 备份策略（BUG-03 修复）：
//   - SaveDevices 每次 rename 覆盖主文件前，先把「上一版完好主文件」轮转为 .bak；
//   - LoadDevices 发现主文件损坏时，将损坏内容另存为 .corrupt.<时间戳> 供排查，
//     绝不用损坏数据覆盖唯一完好的 .bak。
type JSONStorage struct {
	mu        sync.RWMutex
	path      string
	lastWrite string // 上次写入内容的 SHA-256（hex），用于跳过无变化落盘
}

// SaveDevices 保存设备列表（紧凑 JSON + 原子写入：先写临时文件再 rename，PERF-06）
func (s *JSONStorage) SaveDevices(devices []*base.DeviceConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 紧凑序列化：设备量大时体积与耗时均显著低于 MarshalIndent（PERF-06）
	data, err := json.Marshal(devices)
	if err != nil {
		return fmt.Errorf("marshal devices: %w", err)
	}

	sum := sha256.Sum256(data)
	sumHex := hex.EncodeToString(sum[:])
	if sumHex == s.lastWrite {
		return nil // 内容无变化，跳过落盘
	}

	// 轮转：rename 覆盖前把当前完好主文件备份为 .bak
	if old, err := os.ReadFile(s.path); err == nil {
		_ = os.WriteFile(s.path+".bak", old, 0644)
	}

	// 原子写入：先写到临时文件，然后 rename
	tmpPath := s.path + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("write tmp file: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return fmt.Errorf("write tmp data: %w", err)
	}
	_ = f.Sync() // 落盘后再 rename，降低断电丢数据风险
	if err := f.Close(); err != nil {
		return fmt.Errorf("close tmp file: %w", err)
	}

	// 在 Windows 上 rename 目标文件已存在时会覆盖，但需要先确保目标目录存在
	if err := os.Rename(tmpPath, s.path); err != nil {
		// rename 失败时尝试直接写入
		if err2 := os.WriteFile(s.path, data, 0644); err2 != nil {
			return fmt.Errorf("rename failed: %w, direct write also failed: %v", err, err2)
		}
	}

	s.lastWrite = sumHex
	return nil
}

// LoadDevices 加载设备列表（如果主文件损坏，自动尝试从备份恢复）
func (s *JSONStorage) LoadDevices() ([]*base.DeviceConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // 文件不存在不是错误
		}
		return nil, fmt.Errorf("read devices: %w", err)
	}

	var devices []*base.DeviceConfig
	if err := json.Unmarshal(data, &devices); err != nil {
		// 主文件损坏：先留档损坏文件（BUG-03），再尝试从备份恢复
		logger.Warn("设备文件解析失败，尝试从备份恢复", "path", s.path, "error", err)
		corruptPath := fmt.Sprintf("%s.corrupt.%s", s.path, time.Now().Format("20060102-150405"))
		_ = os.WriteFile(corruptPath, data, 0644)
		logger.Warn("损坏的设备文件已另存留档", "path", corruptPath)

		backupPath := s.path + ".bak"
		backupData, backupErr := os.ReadFile(backupPath)
		if backupErr == nil {
			if json.Unmarshal(backupData, &devices) == nil {
				logger.Info("从备份恢复设备列表成功", "count", len(devices))
				// 同步写回主文件（保证退出前恢复生效）；.bak 保持完好原样，不被损坏数据覆盖
				if werr := s.writeAtomic(backupData); werr != nil {
					logger.Warn("恢复数据写回主文件失败", "error", werr)
				}
				return devices, nil
			}
		}
		return nil, fmt.Errorf("unmarshal devices: %w", err)
	}

	return devices, nil
}

// writeAtomic 在持锁或未持锁场景下均可调用的原子写（调用方需保证并发安全）
func (s *JSONStorage) writeAtomic(data []byte) error {
	tmpPath := s.path + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	_ = f.Sync()
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, s.path)
}

// Clear 清空存储
func (s *JSONStorage) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	// 同时清理备份
	_ = os.Remove(s.path + ".bak")
	return nil
}

// SaveDebounced 防抖保存（短时间内多次调用只保存最后一次；带 maxWait 兜底防饿死）
type debouncedStorage struct {
	inner    Storage
	mu       sync.Mutex
	timer    *time.Timer
	maxTimer *time.Timer
	pending  []*base.DeviceConfig
	delay    time.Duration
	maxWait  time.Duration
	flushing bool
	// writeMu 串行化对 inner 的实际写入（flush 与 Flush 两条路径共用），
	// 保证"先拿走的新数据不会先落盘、后落盘的旧数据覆盖新数据"
	writeMu sync.Mutex
}

// NewDebounced 包装一个 Storage，添加防抖功能
func NewDebounced(inner Storage, delay time.Duration) Storage {
	if delay <= 0 {
		delay = 2 * time.Second
	}
	return &debouncedStorage{
		inner:   inner,
		delay:   delay,
		maxWait: 10 * time.Second, // PERF-06：持续写入时最多延迟 10s 必须落盘
	}
}

// SaveDevices 延迟保存（防抖 + maxWait 兜底）
func (d *debouncedStorage) SaveDevices(devices []*base.DeviceConfig) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.pending = devices

	if d.timer != nil {
		d.timer.Stop()
	}
	d.timer = time.AfterFunc(d.delay, func() {
		d.flush()
	})
	// maxWait：若持续重置防抖导致永不落盘，由兜底定时器强制落盘
	if d.maxTimer == nil {
		d.maxTimer = time.AfterFunc(d.maxWait, func() {
			d.mu.Lock()
			if d.timer != nil {
				d.timer.Stop()
				d.timer = nil
			}
			d.mu.Unlock()
			d.flush()
		})
	}
	return nil
}

// flush 执行实际保存（循环直到无新挂起的变更：
// 若一次写盘期间又发生了新的保存，继续写出最新数据，避免变更被无限期搁置）
func (d *debouncedStorage) flush() {
	for {
		d.mu.Lock()
		if d.flushing || d.pending == nil {
			d.mu.Unlock()
			return
		}
		devices := d.pending
		d.pending = nil
		d.flushing = true
		if d.maxTimer != nil {
			d.maxTimer.Stop()
			d.maxTimer = nil
		}
		d.mu.Unlock()

		d.writeMu.Lock()
		err := d.inner.SaveDevices(devices)
		d.writeMu.Unlock()
		if err != nil {
			logger.Error("防抖保存设备失败", "error", err)
		}

		d.mu.Lock()
		d.flushing = false
		more := d.pending != nil
		d.mu.Unlock()
		if !more {
			return
		}
	}
}

// Flush 立即执行挂起的保存
func (d *debouncedStorage) Flush() error {
	d.mu.Lock()
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	if d.maxTimer != nil {
		d.maxTimer.Stop()
		d.maxTimer = nil
	}
	if d.pending == nil {
		d.mu.Unlock()
		return nil
	}
	devices := d.pending
	d.pending = nil
	d.mu.Unlock()

	d.writeMu.Lock()
	defer d.writeMu.Unlock()
	return d.inner.SaveDevices(devices)
}

// LoadDevices 委托给内部存储
func (d *debouncedStorage) LoadDevices() ([]*base.DeviceConfig, error) {
	return d.inner.LoadDevices()
}

// Clear 委托给内部存储
func (d *debouncedStorage) Clear() error {
	d.mu.Lock()
	if d.timer != nil {
		d.timer.Stop()
	}
	if d.maxTimer != nil {
		d.maxTimer.Stop()
	}
	d.pending = nil
	d.mu.Unlock()
	return d.inner.Clear()
}

// noopStorage 空实现（不持久化）
type noopStorage struct{}

func (noopStorage) SaveDevices([]*base.DeviceConfig) error     { return nil }
func (noopStorage) LoadDevices() ([]*base.DeviceConfig, error) { return nil, nil }
func (noopStorage) Clear() error                               { return nil }

// NoopStorage 返回一个空操作的 Storage
func NoopStorage() Storage {
	return noopStorage{}
}

// MigrateLegacyDevices 老版本数据自动迁移（T4）：
// 配置的存储文件不存在、且工作目录下存在旧版默认路径 data/devices.json 时，
// 自动复制到新路径（保留旧文件不删除，迁移幂等可重试）。
// 返回是否发生了迁移。适用于升级后 storage.path 指向新位置的场景。
func MigrateLegacyDevices(targetPath string) (bool, error) {
	if _, err := os.Stat(targetPath); err == nil {
		return false, nil // 新路径已有数据，无需迁移
	} else if !os.IsNotExist(err) {
		return false, fmt.Errorf("检查存储路径失败: %w", err)
	}

	const legacyPath = "data/devices.json"
	if _, err := os.Stat(legacyPath); err != nil {
		return false, nil // 无旧数据
	}

	data, err := os.ReadFile(legacyPath)
	if err != nil {
		return false, fmt.Errorf("读取旧版设备数据失败: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
		return false, fmt.Errorf("创建存储目录失败: %w", err)
	}

	// 直接原子写目标路径（不经过 JSONStorage 以避免携带其内部状态）
	tmpPath := targetPath + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return false, err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmpPath)
		return false, err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmpPath)
		return false, err
	}
	f.Close()
	if err := os.Rename(tmpPath, targetPath); err != nil {
		os.Remove(tmpPath)
		return false, err
	}
	logger.Info("检测到旧版设备数据，已自动迁移", "from", legacyPath, "to", targetPath, "bytes", len(data))
	return true, nil
}
