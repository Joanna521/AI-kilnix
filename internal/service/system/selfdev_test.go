package system

import "testing"

func TestExtractAffectedFiles(t *testing.T) {
	cases := []struct {
		name string
		out  string
		want []string
	}{
		{
			name: "Go 未定义方法",
			out:  "# github.com/kilnix/kilnix/internal/api/handlers\ninternal/api/handlers/system.go:45:14: h.Svc.Status undefined (type *system.Service has no field or method Status)\n",
			want: []string{"internal/api/handlers/system.go"},
		},
		{
			name: "Go 多个文件",
			out: `# github.com/kilnix/kilnix/internal/api/handlers
internal/api/handlers/system.go:45:14: h.Svc.Status undefined
# github.com/kilnix/kilnix/internal/service/system
internal/service/system/service.go:78:2: undefined: commandExists
`,
			want: []string{
				"internal/api/handlers/system.go",
				"internal/service/system/service.go",
			},
		},
		{
			name: "去重",
			out: `internal/api/handlers/system.go:45:14: first
internal/api/handlers/system.go:48:20: second
`,
			want: []string{"internal/api/handlers/system.go"},
		},
		{
			name: "npm / TypeScript 格式（括号行列号）",
			out: "src/stores/app.ts(114,12): error TS2551: Property 'evololutions' does not exist on type '{ loadProjects(): Promise<void>; ... }'\n",
			want: []string{"src/stores/app.ts"},
		},
		{
			name: "npm / TypeScript 格式（冒号行列号）",
			out: "src/views/Project.vue:123:5: error TS2307: Cannot find module 'foo'\n",
			want: []string{"src/views/Project.vue"},
		},
		{
			name: "前端多文件混合",
			out: `src/stores/app.ts(114,12): error TS2551: Property 'evololutions' does not exist
src/views/SelfDev.vue:88:3: error TS2345: Argument of type 'null' is not assignable
web/src/api/index.ts:42:1: error TS2307: Cannot find module 'axios'
`,
			want: []string{
				"src/stores/app.ts",
				"src/views/SelfDev.vue",
				"web/src/api/index.ts",
			},
		},
		{
			name: "无匹配",
			out:  "some random error without file path",
			want: nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := extractAffectedFiles(c.out)
			if len(got) != len(c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("[%d] got %q, want %q", i, got[i], c.want[i])
				}
			}
		})
	}
}
