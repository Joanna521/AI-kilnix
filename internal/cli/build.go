package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// newBuildCmd: kilnix build —— 触发演进引擎，按 PRD 生成/更新代码
func newBuildCmd() *cobra.Command {
	var (
		projectID   uint
		instruction string
	)
	cmd := &cobra.Command{
		Use:   "build",
		Short: "触发演进引擎：生成代码 → commit（后续接沙箱编译+自动修复）",
		RunE: func(cmd *cobra.Command, args []string) error {
			if projectID == 0 {
				return fmt.Errorf("请通过 --project 指定项目 ID (可用 kilnix list 查看)")
			}
			if instruction == "" {
				instruction = "初始 scaffold"
			}
			gs := newGeneratorService()
			evo, err := gs.Evolve(evolveReq(projectID, instruction, "maintain"))
			if err != nil {
				return fmt.Errorf("演进失败: %w", err)
			}
			fmt.Printf("🔥 Kilnix 演进完成:\n")
			fmt.Printf("   📝 Commit: %s\n", evo.CommitHash)
			fmt.Printf("   🎯 类型: %s\n", evo.TriggerType)
			fmt.Printf("   📄 变更文件: %s\n", evo.ChangedFiles)
			return nil
		},
	}
	cmd.Flags().UintVarP(&projectID, "project", "p", 0, "项目 ID")
	cmd.Flags().StringVarP(&instruction, "instruction", "i", "", "演进指令（自然语言）")
	return cmd
}
