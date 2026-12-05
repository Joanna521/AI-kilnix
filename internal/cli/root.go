package cli

import (
	"github.com/spf13/cobra"
)

// NewRootCmd 构造 kilnix 根命令并挂载所有子命令。
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "kilnix",
		Short:         "Kilnix — 把想法烧制成可上线的软件产品",
		Long:          "Kilnix 是一个面向开发者的 AI 代码工坊。需求进，可维护的 Go+Vue3 工程出。\n\n不是一次性 Demo 生成器：每个文件可改、每一层可审查。",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(
		newNewCmd(),
		newBuildCmd(),
		newDeployCmd(),
		newDoctorCmd(),
		newVersionCmd(),
	)
	return root
}
