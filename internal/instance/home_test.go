package instance

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOfficialDefaults(t *testing.T) {
	home, err := filepath.EvalSymlinks(isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, upstream, explicit, want string }{
		{"default", "", "", ".dsh"},
		{"blank", "  ", "", ".dsh"},
		{"tilde", "~/数据", "", "数据"},
		{"upstream", filepath.Join(home, "original"), "", "original"},
		{"explicit", filepath.Join(home, "original"), filepath.Join(home, "other"), "other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DSH_HOME", tc.upstream)
			t.Setenv("DSH_WEB_DSH_HOME", tc.explicit)
			c, installed, err := Load("")
			if err != nil || installed || c.Data != filepath.Join(home, tc.want) || c.Port != 3080 || c.Profile != "web" || c.Root != filepath.Join(home, ".local/share/dsh-web-cli-go") {
				t.Fatalf("unexpected defaults: %+v, %v", c, err)
			}
			for _, p := range []string{c.Root, c.Data} {
				if _, err := os.Lstat(p); !os.IsNotExist(err) {
					t.Fatalf("read created %s", p)
				}
			}
		})
	}
}

func TestSavedHomeDoesNotFollowEnvironment(t *testing.T) {
	home := isolated(t)
	c, _, err := Load("7788")
	if err != nil {
		t.Fatal(err)
	}
	c.Data = filepath.Join(c.Root, "dsh-home")
	c.Node = filepath.Join(c.Root, "node")
	if err := os.MkdirAll(c.Root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := CreateJSON(c.File(), c); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_HOME", filepath.Join(home, "different"))
	got, installed, err := Load("")
	if err != nil || !installed || got != c {
		t.Fatalf("moved a saved instance: %+v, %v", got, err)
	}
	t.Setenv("DSH_WEB_DSH_HOME", filepath.Join(home, ".dsh"))
	if _, _, err := Load(""); err == nil {
		t.Fatal("must not replace the saved data root")
	}
}

func TestOfficialHomeProtection(t *testing.T) {
	home := isolated(t)
	for _, bad := range []string{"~", home, "/", filepath.Join(home, ".dsh", "profiles", "desktop"), filepath.Join(home, ".local/share/dsh-web-cli-go/runtime")} {
		t.Setenv("DSH_HOME", bad)
		if _, _, err := Load(""); err == nil {
			t.Errorf("unsafe home accepted: %s", bad)
		}
	}
	t.Setenv("DSH_HOME", "")
	if err := os.Symlink(t.TempDir(), filepath.Join(home, ".dsh")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(""); err == nil {
		t.Fatal("implicit desktop link accepted")
	}
}
