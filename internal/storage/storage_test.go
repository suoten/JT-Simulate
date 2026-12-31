package storage

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMigrateLegacyDevices T4：旧版 data/devices.json 自动迁移到新路径
func TestMigrateLegacyDevices(t *testing.T) {
	// 注意：MigrateLegacyDevices 固定读取相对路径 data/devices.json，
	// 测试通过 chdir 到临时目录隔离
	tmp := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWd) })

	legacyContent := `{"devices":[{"id":"dev1","phone":"013800001234","protocol":"jt808"}]}`
	if err := os.MkdirAll("data", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("data/devices.json", []byte(legacyContent), 0644); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(tmp, "newstore", "devices.json")

	// 第一次：应发生迁移
	migrated, err := MigrateLegacyDevices(target)
	if err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	if !migrated {
		t.Fatal("期望发生迁移，实际未迁移")
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("读取迁移结果失败: %v", err)
	}
	if string(got) != legacyContent {
		t.Errorf("迁移内容不一致: got %q", got)
	}
	// 旧文件必须保留
	if _, err := os.Stat("data/devices.json"); err != nil {
		t.Error("旧文件被删除，违反迁移原则")
	}

	// 第二次：目标已存在，应幂等跳过
	migrated, err = MigrateLegacyDevices(target)
	if err != nil {
		t.Fatalf("二次迁移出错: %v", err)
	}
	if migrated {
		t.Error("目标已存在时不应重复迁移")
	}

	// 无旧数据时：安静返回 false
	if err := os.RemoveAll("data"); err != nil {
		t.Fatal(err)
	}
	target2 := filepath.Join(tmp, "other", "devices.json")
	migrated, err = MigrateLegacyDevices(target2)
	if err != nil || migrated {
		t.Errorf("无旧数据应返回 (false, nil)，实际 (%v, %v)", migrated, err)
	}
}
