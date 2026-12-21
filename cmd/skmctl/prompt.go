package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

func isInteractive(stdin io.Reader) bool {
	file, ok := stdin.(*os.File)
	if !ok {
		return false
	}

	info, err := file.Stat()
	if err != nil {
		return false
	}

	return info.Mode()&os.ModeCharDevice != 0
}

func promptYesNo(stdin io.Reader, stdout io.Writer, question string, defaultYes bool) (bool, error) {
	reader := bufio.NewReader(stdin)
	hint := "[y/N]"
	if defaultYes {
		hint = "[Y/n]"
	}

	for {
		fmt.Fprintf(stdout, "%s %s ", question, hint)

		line, err := reader.ReadString('\n')
		if err != nil && line == "" {
			return false, err
		}

		switch strings.ToLower(strings.TrimSpace(line)) {
		case "":
			return defaultYes, nil
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		default:
			fmt.Fprintln(stdout, "Please answer 'y' or 'n'")
		}
	}
}
