package main

import (
	"errors"
	"fmt"
	"io"

	"github.com/sk8thing/arch-skm/internal/clean"
	"github.com/sk8thing/arch-skm/internal/config"
	"github.com/spf13/cobra"
)

const cleanExample = `  # Remove cloned kernels and makepkg build output
  skmctl clean

  # Clean without asking for confirmation
  skmctl clean --noconfirm`

var cleanCmd = &cobra.Command{
	Use:     "clean",
	Short:   "Remove cloned kernels and makepkg build output",
	Long:    "Remove the contents of BUILD_DIR and MAKEPKG_DIR.",
	Example: cleanExample,
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}

		out := cmd.OutOrStdout()
		fmt.Fprintf(out, "This will remove the contents of:\n")
		fmt.Fprintf(out, "  BUILD_DIR   %s\n", cfg.BuildDir)
		fmt.Fprintf(out, "  MAKEPKG_DIR %s\n", cfg.MakepkgDir)

		noConfirm, _ := cmd.Flags().GetBool("noconfirm")
		if !noConfirm {
			if !isInteractive(cmd.InOrStdin()) {
				return fmt.Errorf("clean requires confirmation; rerun with --noconfirm")
			}

			ok, err := promptYesNo(cmd.InOrStdin(), out, "Remove these directories' contents?", false)
			if err != nil {
				if errors.Is(err, io.EOF) {
					return fmt.Errorf("clean requires confirmation; rerun with --noconfirm")
				}
				return fmt.Errorf("read confirmation: %w", err)
			}
			if !ok {
				fmt.Fprintln(out, "Aborted")
				return nil
			}
		}

		return clean.Run(cmd.Context(), clean.Options{
			Dirs:   []string{cfg.BuildDir, cfg.MakepkgDir},
			Stdout: out,
		})
	},
}

func init() {
	cleanCmd.Flags().Bool("noconfirm", false, "Do not ask for confirmation")

	rootCmd.AddCommand(cleanCmd)
}
