package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

const version = "0.0.1"

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "打印 Kilnix 版本",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Printf("kilnix %s\n", version)
			return nil
		},
	}
}
