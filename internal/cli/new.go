package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// newNewCmd: kilnix new <name> —— 问答收集需求, 生成 PRD + 数据模型 (kilnix.yaml)
func newNewCmd() *cobra.Command {
	var (
		description string
		techStack   string
	)
	cmd := &cobra.Command{
		Use:   "new <name>",
		Short: "新建项目: 收集需求 → 生成 PRD + 数据模型",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			ps := newProjectService()
			p, err := ps.Create(projectCreateReq(name, description, techStack))
			if err != nil {
				return fmt.Errorf("创建项目失败: %w", err)
			}
			fmt.Printf("🔥 Kilnix: 项目 [%s] 已创建\n", name)
			fmt.Printf("   📁 Git 仓库: %s\n", p.GitPath)
			fmt.Printf("   📄 PRD: kilnix.yaml\n")
			fmt.Printf("   👉 下一步: kilnix evolve %d --instruction \"...\"\n", p.ID)
			return nil
		},
	}
	cmd.Flags().StringVarP(&description, "desc", "d", "", "项目描述")
	cmd.Flags().StringVarP(&techStack, "stack", "s", "go-vue3", "技术栈 (go-vue3)")
	return cmd
}
