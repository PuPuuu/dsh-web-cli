package instance

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestWindowsCreatePrivate(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "私有目录")
	if err := PrivateDir(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("核验不存在的目录：%v", err)
	}
	if err := CreatePrivate(filepath.Join(dir, "child")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("不应创建缺失的父目录：%v", err)
	}
	if err := CreatePrivate(dir); err != nil {
		t.Fatal(err)
	}
	if err := CreatePrivate(dir); !errors.Is(err, os.ErrExist) {
		t.Fatalf("不应接管已有目录：%v", err)
	}
	if err := PrivateDir(dir); err != nil {
		t.Fatal(err)
	}
	p, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkWindowsDir(p, "S-1-0-0"); err == nil {
		t.Fatal("不应通过错误的所有者核验")
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := PrivateDir(file); err == nil {
		t.Fatal("不应接受普通文件")
	}
}

func TestWindowsPrivateDACL(t *testing.T) {
	user, err := currentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	if checkPrivateACL(nil, user) == nil || checkPrivateACL(&winACL{revision: 2, size: 8}, user) == nil {
		t.Fatal("缺失或空 DACL 不应通过")
	}
	owner := "(A;OICI;FA;;;" + user + ")"
	for _, tc := range []struct {
		name, entries string
		private       bool
	}{
		{"system-admins", owner + "(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)", true},
		{"everyone-read", owner + "(A;;FR;;;WD)", false},
		{"users-inherit-only", owner + "(A;OICIIO;FR;;;BU)", false},
		{"authenticated-users", owner + "(A;OICI;FR;;;AU)", false},
		{"deny", "(D;;0x2;;;WD)" + owner, false},
		{"no-inheritance", "(A;;FA;;;" + user + ")", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "parent")
			p, err := syscall.UTF16PtrFromString(dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := mkdirSDDL(p, "O:"+user+"D:P"+tc.entries); err != nil {
				t.Fatal(err)
			}
			if err := PrivateDir(dir); (err == nil) != tc.private {
				t.Fatalf("预期私有=%t，核验结果：%v", tc.private, err)
			}
			if tc.name == "authenticated-users" {
				if err := CreatePrivate(filepath.Join(dir, "child")); err != nil {
					t.Fatalf("新目录不应继承父目录的宽松授权：%v", err)
				}
				if err := PrivateDir(dir); err == nil {
					t.Fatal("不应改写父目录的 DACL")
				}
			}
		})
	}
}

func TestWindowsPrivateReparsePoint(t *testing.T) {
	base := t.TempDir()
	dir, link := filepath.Join(base, "target"), filepath.Join(base, "link")
	if err := CreatePrivate(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, link); err != nil {
		if errors.Is(err, syscall.ERROR_PRIVILEGE_NOT_HELD) {
			t.Skip("当前测试账户无权创建符号链接")
		}
		t.Fatal(err)
	}
	if err := PrivateDir(link); err == nil {
		t.Fatal("不应跟随重解析点")
	}
	if err := CreatePrivate(filepath.Join(link, "child")); err == nil {
		t.Fatal("不应通过重解析点创建目录")
	}
	if _, err := os.Lstat(filepath.Join(dir, "child")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("目标目录不应发生变化：%v", err)
	}
}
