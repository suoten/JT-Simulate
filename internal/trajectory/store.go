package trajectory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store 轨迹文件存储（JSON 落盘，目录默认 data/routes）
type Store struct {
	mu  sync.Mutex // BUG-12：串行化保存/删除，防止并发写同名轨迹互相损坏
	dir string
}

// NewStore 创建存储（目录不存在时在保存时自动创建，构造不失败）
func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

// routeMeta 轻量索引元数据（PERF-03：列表接口只读本文件，
// 不再全量解析 20MB 轨迹 JSON 并重算 Haversine 距离）
type routeMeta struct {
	Name       string  `json:"name"`
	Source     string  `json:"source"`
	HasTime    bool    `json:"has_time"`
	TotalDistM float64 `json:"total_distance_m"`
	DurationS  float64 `json:"duration_s"`
	PointCount int     `json:"point_count"`
}

// SanitizeName 清洗轨迹名称：仅保留中文、字母、数字、下划线、连字符，
// 其余字符替换为下划线；长度限制 1-64。返回空视为非法。
func SanitizeName(name string) (string, error) {
	var b strings.Builder
	for _, r := range strings.TrimSpace(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		case r >= 0x4e00 && r <= 0x9fff: // CJK 基本区
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	s := b.String()
	// 去除首尾下划线与内部的连续下划线
	s = strings.Trim(s, "_")
	for strings.Contains(s, "__") {
		s = strings.ReplaceAll(s, "__", "_")
	}
	if s == "" {
		return "", fmt.Errorf("轨迹名称不能为空（仅支持中文、字母、数字、下划线、连字符）")
	}
	runes := []rune(s)
	if len(runes) > 64 {
		s = string(runes[:64])
	}
	// 防御：不允许形如 "." 或 ".." 的目录语义
	if s == "." || s == ".." {
		return "", fmt.Errorf("轨迹名称非法")
	}
	return s, nil
}

func (s *Store) fileOf(name string) (string, error) {
	clean, err := SanitizeName(name)
	if err != nil {
		return "", err
	}
	return filepath.Join(s.dir, clean+".json"), nil
}

// Save 保存轨迹（原子写：唯一临时文件 + 重命名）。名称会被清洗并回写到 route.Name。
func (s *Store) Save(r *Route) error {
	clean, err := SanitizeName(r.Name)
	if err != nil {
		return err
	}
	r.Name = clean
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("创建轨迹目录失败: %w", err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("序列化轨迹失败: %w", err)
	}
	target := filepath.Join(s.dir, clean+".json")

	s.mu.Lock()
	defer s.mu.Unlock()

	// BUG-12：os.CreateTemp 生成唯一临时文件，替代固定 .tmp（并发上传不再互相覆盖）
	f, err := os.CreateTemp(s.dir, clean+"-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("写入轨迹文件失败: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("关闭临时文件失败: %w", err)
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存轨迹文件失败: %w", err)
	}
	s.writeMetaLocked(r)
	return nil
}

// writeMetaLocked 写入/更新轻量索引（调用方需持有 s.mu）
func (s *Store) writeMetaLocked(r *Route) {
	meta := routeMeta{
		Name:       r.Name,
		Source:     r.Source,
		HasTime:    r.HasTime,
		TotalDistM: r.TotalDistM,
		DurationS:  r.DurationS,
		PointCount: len(r.Points),
	}
	data, err := json.Marshal(meta)
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(s.dir, r.Name+".meta.json"), data, 0o644)
}

// Get 按名称加载轨迹（含重算累计距离）
func (s *Store) Get(name string) (*Route, error) {
	path, err := s.fileOf(name)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("轨迹 %q 不存在", name)
		}
		return nil, fmt.Errorf("读取轨迹失败: %w", err)
	}
	var r Route
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("解析轨迹文件失败: %w", err)
	}
	if len(r.Points) < 2 {
		return nil, fmt.Errorf("轨迹 %q 数据不完整", r.Name)
	}
	r.recompute()
	return &r, nil
}

// List 列出所有轨迹（按名称排序）。
// PERF-03：优先读取 .meta.json 轻量索引（仅数 KB），
// 索引缺失或比主文件旧时才回退到全量解析并补写索引。
func (s *Store) List() ([]*Route, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []*Route{}, nil
		}
		return nil, err
	}
	routes := make([]*Route, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || strings.HasSuffix(e.Name(), ".meta.json") {
			continue
		}
		path := filepath.Join(s.dir, e.Name())

		// 尝试轻量索引路径
		if r := s.loadMeta(path); r != nil {
			routes = append(routes, r)
			continue
		}

		// 回退：全量解析
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var r Route
		if err := json.Unmarshal(data, &r); err != nil || len(r.Points) < 2 {
			continue // 跳过损坏文件
		}
		r.recompute()
		routes = append(routes, &r)
		// 补写索引，下次列表直接走轻量路径
		s.mu.Lock()
		s.writeMetaLocked(&r)
		s.mu.Unlock()
	}
	sort.Slice(routes, func(i, j int) bool { return routes[i].Name < routes[j].Name })
	return routes, nil
}

// loadMeta 读取轻量索引；索引缺失/损坏/过期（旧于主文件）返回 nil
func (s *Store) loadMeta(routePath string) *Route {
	metaPath := strings.TrimSuffix(routePath, ".json") + ".meta.json"
	info, err := os.Stat(routePath)
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return nil
	}
	var meta routeMeta
	if err := json.Unmarshal(data, &meta); err != nil || meta.PointCount < 2 {
		return nil
	}
	// 索引过期检测：主文件修改时间晚于索引时不可信
	if mi, err := os.Stat(metaPath); err != nil || mi.ModTime().Add(time.Second).Before(info.ModTime()) {
		return nil
	}
	return &Route{
		Name:       meta.Name,
		Source:     meta.Source,
		HasTime:    meta.HasTime,
		TotalDistM: meta.TotalDistM,
		DurationS:  meta.DurationS,
		Points:     make([]Point, meta.PointCount), // 仅用于 len(r.Points) 计数展示
	}
}

// Delete 删除轨迹文件（含索引）
func (s *Store) Delete(name string) error {
	path, err := s.fileOf(name)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(path); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("轨迹 %q 不存在", name)
		}
		return fmt.Errorf("删除轨迹失败: %w", err)
	}
	_ = os.Remove(strings.TrimSuffix(path, ".json") + ".meta.json")
	return nil
}
