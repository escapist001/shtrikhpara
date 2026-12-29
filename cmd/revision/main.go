package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"

	"github.com/escapist001/shtrikhpara/internal/revision"
)

func main() {
	project := flag.String("project", "web/public/demo", "directory with a revision project")
	decisionsFile := flag.String("decisions", "", "optional JSON file of review decisions")
	check := flag.Bool("check", false, "exit with status 1 when checks remain open")
	studioOperation := flag.String("studio", "", "studio operation: compare, csv, release, bundle, verify, verify-bundle, inspect-bundle")
	input := flag.String("input", "-", "studio input file, or - for stdin")
	flag.Parse()

	var status int
	var err error
	if *studioOperation != "" {
		status, err = runStudio(*studioOperation, *input, *check)
	} else {
		status, err = run(*project, *decisionsFile, *check)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Exit(status)
}

func run(project, decisionsFile string, check bool) (int, error) {
	var decisions []revision.Decision
	if decisionsFile != "" {
		data, err := os.ReadFile(decisionsFile)
		if err != nil {
			return 0, err
		}
		decisions, err = revision.DecodeDecisions(data)
		if err != nil {
			return 0, err
		}
	}
	files := os.DirFS(project)
	report, err := revision.Evaluate(func(name string) ([]byte, error) {
		return fs.ReadFile(files, name)
	}, decisions)
	if err != nil {
		return 0, err
	}
	data, err := report.JSON()
	if err != nil {
		return 0, err
	}
	if _, err := os.Stdout.Write(data); err != nil {
		return 0, err
	}
	if check && report.Open > 0 {
		return 1, nil
	}
	return 0, nil
}
