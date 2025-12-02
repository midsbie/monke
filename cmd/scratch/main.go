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
	runCommand()
}

func runCommand() {
	// Accept cmd as a command-line argument
	cmd := flag.String("cmd", "", "command to run")
	flag.Parse()
	if cmd == nil || *cmd == "" {
		panic("cmd argument is required")
	}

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

	desc, err := t.Describe(a)
	if err != nil {
		panic(err.Error())
	}
	fmt.Printf("TOOL DESCRIPTION\n----------------\nTitle: %s\nKind: %s\nPreview: %s\nLocations: %+v\n",
		desc.Title, desc.Kind, desc.Preview, desc.Locations)

	rt := t.Run(context.Background(), a)
	fmt.Printf("\nRUN\n----------------\n")
	switch r := rt.(type) {
	case tools.ToolSuccess:
		fmt.Println(r.Content)
	case tools.ToolFailure:
		fmt.Println(r.Error(), r.PartialContent)
	}
	fmt.Println()
}
