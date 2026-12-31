package storage

import (
	"path/filepath"
	"testing"

	"github.com/suoten/jt-simulate/internal/simulator/base"
)

func newTestDevice(id, phone string) *base.DeviceConfig {
	return &base.DeviceConfig{
		ID:       id,
		Protocol: "jt808",
		Phone:    phone,
		Plate:    "京A10000",
		AuthCode: "auth-" + id,
	}
}

// F2：SQLite 后端基本生命周期
func TestSQLiteStorageRoundtrip(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "devices.db")
	st, err := NewSQLiteStorage(dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()

	// 保存两台
	if err := st.SaveDevices([]*base.DeviceConfig{
		newTestDevice("dev-a", "013800000001"),
		newTestDevice("dev-b", "013800000002"),
	}); err != nil {
		t.Fatalf("save: %v", err)
	}

	got, err := st.LoadDevices()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("期望 2 台设备，实际 %d", len(got))
	}
	if got[0].ID != "dev-a" || got[1].ID != "dev-b" {
		t.Errorf("按 ID 排序不符: %s, %s", got[0].ID, got[1].ID)
	}
	if got[0].Phone != "013800000001" || got[0].Plate != "京A10000" {
		t.Errorf("字段内容不符: %+v", got[0])
	}

	// 全量同步语义：删除 dev-b、修改 dev-a
	devA := newTestDevice("dev-a", "013800000099")
	devA.AuthCode = "auth-updated"
	if err := st.SaveDevices([]*base.DeviceConfig{devA}); err != nil {
		t.Fatalf("save sync: %v", err)
	}
	got, err = st.LoadDevices()
	if err != nil {
		t.Fatalf("load2: %v", err)
	}
	if len(got) != 1 || got[0].ID != "dev-a" || got[0].Phone != "013800000099" || got[0].AuthCode != "auth-updated" {
		t.Errorf("全量同步结果不符: %+v", got)
	}

	// 清空
	if err := st.Clear(); err != nil {
		t.Fatalf("clear: %v", err)
	}
	got, _ = st.LoadDevices()
	if len(got) != 0 {
		t.Errorf("Clear 后应无设备，实际 %d", len(got))
	}
}

// 重开连接数据仍在（持久化验证）
func TestSQLitePersistence(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "devices.db")

	st, err := NewSQLiteStorage(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveDevices([]*base.DeviceConfig{newTestDevice("keep", "013800000123")}); err != nil {
		t.Fatal(err)
	}
	st.Close()

	st2, err := NewSQLiteStorage(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	got, err := st2.LoadDevices()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "keep" {
		t.Errorf("重开后数据丢失: %+v", got)
	}
}

// Open 工厂分发
func TestOpenFactory(t *testing.T) {
	dir := t.TempDir()

	if _, _, err := Open("", ""); err != nil {
		t.Errorf("空类型应回退 JSON: %v", err)
	}
	if _, _, err := Open("json", filepath.Join(dir, "a.json")); err != nil {
		t.Errorf("json: %v", err)
	}
	if _, _, err := Open("unknown", ""); err == nil {
		t.Error("未知类型应报错")
	}
	st, closeFn, err := Open("sqlite", filepath.Join(dir, "b.db"))
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	if err := st.SaveDevices([]*base.DeviceConfig{newTestDevice("x", "013800000000")}); err != nil {
		t.Fatal(err)
	}
	_ = closeFn()
}
