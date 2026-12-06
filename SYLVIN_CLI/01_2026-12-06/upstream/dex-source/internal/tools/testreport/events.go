package testreport

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"dex/internal/core/files"
)

type testEvent struct {
	Time    time.Time
	Action  string
	Package string
	Test    string
	Elapsed float64
	Output  string
}

type limitedOutput struct {
	Text      string
	Truncated bool
}

type testNode struct {
	Name     string
	Status   string
	Elapsed  float64
	Timed    bool
	Observed bool
	Output   limitedOutput
	Children map[string]bool
}

type packageRun struct {
	Name   string
	Status string
	Output limitedOutput
	Tests  map[string]*testNode
}

type testRun struct {
	Suite      string
	Packages   map[string]*packageRun
	Warnings   []string
	First      time.Time
	Last       time.Time
	HasTime    bool
	EventCount int
}

const outputLimit = 32 * 1024

func (o *limitedOutput) append(value string) {
	if len(value) == 0 {
		return
	}

	remaining := outputLimit - len(o.Text)
	if remaining <= 0 {
		o.Truncated = true
		return
	}

	if len(value) > remaining {
		value = value[:remaining]
		for !utf8.ValidString(value) && len(value) > 0 {
			value = value[:len(value)-1]
		}

		o.Truncated = true
	}

	o.Text += value
}

func readTestRun(path, suite string) (result *testRun, retErr error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}

	defer func() { retErr = files.JoinClose(retErr, f) }()

	run := &testRun{Suite: suite, Packages: make(map[string]*packageRun)}
	decoder := json.NewDecoder(f)

	for {
		var event testEvent
		if err := decoder.Decode(&event); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}

			run.Warnings = append(run.Warnings, fmt.Sprintf("%s: incomplete or invalid JSON after %d events: %v", suite, run.EventCount, err))

			break
		}

		run.EventCount++
		run.consume(event)
	}

	if run.EventCount == 0 {
		run.Warnings = append(run.Warnings, suite+": no Go test events were found")
	}

	return run, nil
}

func (r *testRun) consume(event testEvent) {
	if !event.Time.IsZero() {
		if !r.HasTime || event.Time.Before(r.First) {
			r.First = event.Time
		}

		if !r.HasTime || event.Time.After(r.Last) {
			r.Last = event.Time
		}

		r.HasTime = true
	}

	if event.Package == "" {
		return
	}

	pkg := r.Packages[event.Package]
	if pkg == nil {
		pkg = &packageRun{Name: event.Package, Tests: make(map[string]*testNode)}
		r.Packages[event.Package] = pkg
	}

	if event.Test == "" {
		switch event.Action {
		case "pass", "fail", "skip":
			pkg.Status = event.Action
		case "build-fail":
			pkg.Status = "fail"
		case "output", "build-output":
			pkg.Output.append(event.Output)
		}

		return
	}

	if strings.HasPrefix(event.Test, "/") {
		r.Warnings = append(r.Warnings, fmt.Sprintf("%s: invalid test name %q in package %s", r.Suite, event.Test, event.Package))
		return
	}

	node := pkg.node(event.Test)
	node.Observed = true

	switch event.Action {
	case "pass", "fail", "skip":
		node.Status = event.Action
		node.Elapsed = event.Elapsed
		node.Timed = true
	case "output":
		node.Output.append(event.Output)
	}
}

func (p *packageRun) node(name string) *testNode {
	segments := strings.Split(name, "/")

	current := ""
	for _, segment := range segments {
		if current == "" {
			current = segment
		} else {
			parent := p.Tests[current]
			next := current + "/" + segment
			parent.Children[next] = true
			current = next
		}

		if p.Tests[current] == nil {
			p.Tests[current] = &testNode{Name: current, Children: make(map[string]bool)}
		}
	}

	return p.Tests[name]
}

func (r *testRun) packageNames() []string {
	names := make([]string, 0, len(r.Packages))
	for name := range r.Packages {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}
