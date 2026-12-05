package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// newDeployCmd: kilnix deploy —— 产出可部署产物
func newDeployCmd() *cobra.Command {
	var projectID uint
	cmd := &cobra.Command{
		Use:   "deploy",
		Short: "产出可部署产物 (docker-compose / 部署包)",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("🔥 Kilnix: 正在生成部署产物...")
			fmt.Println("   (占位实现) 后续将: 生成 docker-compose / 部署包")
			_ = projectID
			return nil
		},
	}
	cmd.Flags().UintVarP(&projectID, "project", "p", 0, "项目 ID")
	return cmd
}
