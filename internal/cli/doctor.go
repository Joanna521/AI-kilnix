package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// newDoctorCmd: kilnix doctor —— 检查环境/数据库/沙箱
func newDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "检查环境、数据库、AI 配置",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("🔥 Kilnix doctor")

			ok := true
			if err := ensureRepoInit(); err != nil {
				fmt.Printf("   ❌ SQLite 数据库: %v\n", err)
				ok = false
			} else {
				fmt.Println("   ✅ SQLite 数据库")
			}

			fmt.Println("   ⏳ Docker 沙箱  : (待实现)")
			fmt.Println("   ⏳ AI 模型配置  : (待实现)")

			if !ok {
				return fmt.Errorf("环境检查未通过")
			}
			return nil
		},
	}
}
