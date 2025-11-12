// Command scratch is a developer-only entrypoint for experimenting with and validating internal
// packages.  It provides an isolated binary target where code can be invoked, modified, and
// executed without affecting production commands.  Nothing in this package is considered stable or
// part of the project’s public interface; its contents may be rewritten or discarded at any time.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/midsbie/monke/internal/tools"
	"github.com/midsbie/monke/internal/workspace"
)

func main() {
	// runEditFile()
	runCommand()
}

func runEditFile() {
	cwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}

	ws, err := workspace.New(cwd)
	if err != nil {
		panic(err.Error())
	}

	// Accept path as a command-line argument
	path := flag.String("path", "", "relative path to target file")
	flag.Parse()
	if path == nil || *path == "" {
		panic("path argument is required")
	}

	t := tools.EditFileTool{WS: ws}
	a := tools.NewArgs(map[string]any{
		"path": *path,
		"old_string": `	version = "dev"
	commit  = "unknown"`,
		"new_string": `	version = "0.1.0"
	commit  = "abcd1234"`,
	})

	r, err := t.PermissionText(a)
	if err != nil {
		panic(err.Error())
	}
	fmt.Printf("Permission text:\n----------------\n%s\n", r)

	rt := t.Run(context.Background(), a)
	fmt.Printf("\nRun:\n----------------\n")
	switch r := rt.(type) {
	case tools.ToolSuccess:
		fmt.Println(r.Content)
	case tools.ToolFailure:
		fmt.Println(r.Error(), r.PartialContent)
	}
	fmt.Println()
}

func runCommand() {
	// Accept cmd as a command-line argument
	cmd := flag.String("cmd", "", "command to run")
	flag.Parse()
	if cmd == nil || *cmd == "" {
		panic("cmd argument is required")
	}

	//	c := exec.Command("sh", "-c", *cmd)
	// 	c := exec.Command("sh", "-c", "git shortlog -sn")
	// 	output, err := c.CombinedOutput()
	// 	if err != nil {
	// 		panic(err)
	// 	}
	//
	// 	fmt.Println("Output:", string(output))
	// 	if true {
	// 		panic("")
	// 	}

	cwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}

	ws, err := workspace.New(cwd)
	if err != nil {
		panic(err.Error())
	}

	t := tools.RunCommandTool{WS: ws}
	a := tools.NewArgs(map[string]any{
		"command":    *cmd,
		"executable": "sh", // dev-only placeholder; production paths set real program
		"workdir":    ws.Root().Rel(),
	})

	r, err := t.PermissionText(a)
	if err != nil {
		panic(err.Error())
	}
	fmt.Printf("Permission text:\n----------------\n%s\n", r)

	rt := t.Run(context.Background(), a)
	fmt.Printf("\nRun:\n----------------\n")
	switch r := rt.(type) {
	case tools.ToolSuccess:
		fmt.Println(r.Content)
	case tools.ToolFailure:
		fmt.Println(r.Error(), r.PartialContent)
	}
	fmt.Println()
}
