package safepath

import (
	"path/filepath"
	"testing"
)

func TestCleanProjectName(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"my-app", "my-app", false},
		{"  我的   应用  ", "我的 应用", false},
		{"a/b", "", true},
		{"..", "", true},
		{`..\evil`, "", true},
		{"", "", true},
		{"   ", "", true},
		{"null\x00byte", "", true},
	}
	for _, tc := range cases {
		got, err := CleanProjectName(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("CleanProjectName(%q) 期望报错，实际得到 %q", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("CleanProjectName(%q) 意外报错: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("CleanProjectName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestProjectDirRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	if _, err := ProjectDir(root, 1, "../../etc"); err == nil {
		t.Fatal("期望拒绝路径穿越的项目名")
	}
	dir, err := ProjectDir(root, 7, "我的应用")
	if err != nil {
		t.Fatalf("正常项目名不应报错: %v", err)
	}
	want := filepath.Join(root, "7_我的应用")
	if dir != want {
		t.Fatalf("ProjectDir = %q, want %q", dir, want)
	}
}

func TestResolveWithin(t *testing.T) {
	base := t.TempDir()
	got, err := ResolveWithin(base, "backend/internal/main.go")
	if err != nil {
		t.Fatalf("正常相对路径不应报错: %v", err)
	}
	if got != filepath.Join(base, "backend/internal/main.go") {
		t.Fatalf("unexpected path: %s", got)
	}

	bad := []string{"../outside.txt", "../../etc/passwd", "/etc/passwd", "", "a/../../b"}
	for _, rel := range bad {
		if _, err := ResolveWithin(base, rel); err == nil {
			t.Errorf("ResolveWithin(%q) 期望报错", rel)
		}
	}
}
