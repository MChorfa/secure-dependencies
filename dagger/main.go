// Package main defines the dep-analysis Dagger module.
//
// The module runs each package analysis in a fresh isolated Python container,
// eliminating cross-contamination and providing caching and retry at the
// orchestration layer. The hardened Python scripts in references/scripts/
// handle per-package network calls and analysis inside the container.
package main

import (
	"context"
	"encoding/json"
	"fmt"

	"main/internal/dagger"
)

// DepAnalysis is the Dagger module root type.
type DepAnalysis struct{}

// Check runs the full analysis pipeline for a project directory.
// It calls Init, loops Review until SESSION_COMPLETE, then calls Report.
// Returns a directory containing all signals files and the final report.
//
// mode must be one of: UPDATE, NEW, CURRENT.
func (m *DepAnalysis) Check(
	ctx context.Context,
	// projectDir is the directory containing the project lockfile.
	projectDir *dagger.Directory,
	// mode is UPDATE, NEW, or CURRENT.
	mode string,
) (*dagger.Directory, error) {
	if err := validateMode(mode); err != nil {
		return nil, err
	}

	sessionFile, err := m.Init(ctx, projectDir, mode)
	if err != nil {
		return nil, fmt.Errorf("init: %w", err)
	}

	output := dag.Directory()

	for {
		reviewDir, err := m.Review(ctx, projectDir, sessionFile)
		if err != nil {
			return nil, fmt.Errorf("review: %w", err)
		}

		resultJSON, err := reviewDir.File("result.json").Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read result.json: %w", err)
		}

		var meta reviewMeta
		if err := json.Unmarshal([]byte(resultJSON), &meta); err != nil {
			return nil, fmt.Errorf("parse result.json: %w", err)
		}

		if meta.PackageName != "" {
			signalsContent, err := reviewDir.File("signals.txt").Contents(ctx)
			if err == nil {
				output = output.WithNewFile("assessments/"+meta.PackageName+".txt", signalsContent)
			}
		}

		sessionFile = reviewDir.File("session.json")

		if meta.Done || meta.Risk == "CRITICAL" {
			break
		}
	}

	report, err := m.Report(ctx, sessionFile)
	if err != nil {
		return nil, fmt.Errorf("report: %w", err)
	}
	reportContent, err := report.Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read report: %w", err)
	}
	output = output.WithNewFile("report.md", reportContent)
	return output, nil
}

// Init seeds the BFS queue from a project directory.
// Returns session JSON as a File for use with Review().
func (m *DepAnalysis) Init(
	ctx context.Context,
	// projectDir is the directory containing the project lockfile.
	projectDir *dagger.Directory,
	// mode is UPDATE, NEW, or CURRENT.
	mode string,
) (*dagger.File, error) {
	_ = ctx
	if err := validateMode(mode); err != nil {
		return nil, err
	}

	scripts := scriptsDir()
	ctr := buildAnalysisContainer(projectDir, scripts).
		WithExec([]string{
			"python3", "/scripts/dep_session.py", "init",
			"--from", "auto",
			"--root", "/project",
			"--mode", mode,
			"--session", "/session/session.json",
		})

	return ctr.Directory("/session").File("session.json"), nil
}

// Review analyzes the next package in the session queue.
// Returns a directory containing:
//
//	session.json : updated session state (pass to the next Review() or Report())
//	signals.txt  : dep_review.py output for the AI to read
//	result.json  : {"package_name":"...","risk":"...","done":false}
func (m *DepAnalysis) Review(
	ctx context.Context,
	// projectDir is the directory containing the project lockfile.
	projectDir *dagger.Directory,
	// session is the current session state file (from Init or a prior Review).
	session *dagger.File,
) (*dagger.Directory, error) {
	scripts := scriptsDir()
	statusCtr := buildAnalysisContainer(projectDir, scripts).
		WithMountedFile("/session/session.json", session).
		WithExec([]string{
			"python3", "/scripts/dep_session.py", "status",
			"--session", "/session/session.json",
		})

	statusRaw, err := statusCtr.Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("session status: %w", err)
	}

	parsed, err := parseStatus(statusRaw)
	if err != nil {
		return nil, err
	}

	meta := reviewMeta{
		PackageName: parsed.CurrentPackage,
		Risk:        parsed.Risk,
		Done:        parsed.Done,
	}
	metaJSON, _ := json.Marshal(meta)

	if parsed.Done {
		return dag.Directory().
			WithFile("session.json", session).
			WithNewFile("signals.txt", "SESSION_COMPLETE\n").
			WithNewFile("result.json", string(metaJSON)), nil
	}

	reviewCtr := buildAnalysisContainer(projectDir, scripts).
		WithMountedFile("/session/session.json", session).
		WithExec([]string{
			"python3", "/scripts/dep_review.py",
			"--session", "/session/session.json",
			"--output-dir", "/output",
		})

	return dag.Directory().
		WithFile("session.json", reviewCtr.Directory("/session").File("session.json")).
		WithFile("signals.txt", reviewCtr.Directory("/output").File("signals.txt")).
		WithNewFile("result.json", string(metaJSON)), nil
}

// Report generates the markdown summary from a completed session.
func (m *DepAnalysis) Report(
	ctx context.Context,
	// session is the final session state file.
	session *dagger.File,
) (*dagger.File, error) {
	_ = ctx
	ctr := dag.Container().
		From("python:3.12-slim").
		WithMountedFile("/session/session.json", session).
		WithMountedDirectory("/scripts", dag.CurrentModule().Source().Directory("../references/scripts")).
		WithExec([]string{
			"python3", "/scripts/dep_session.py", "report",
			"--session", "/session/session.json",
			"--output", "/report.md",
		})
	return ctr.File("/report.md"), nil
}

func validateMode(mode string) error {
	switch mode {
	case "UPDATE", "NEW", "CURRENT":
		return nil
	default:
		return fmt.Errorf("mode must be UPDATE, NEW, or CURRENT; got %q", mode)
	}
}

// scriptsDir returns the references/scripts directory from the module source.
func scriptsDir() *dagger.Directory {
	return dag.CurrentModule().Source().Directory("../references/scripts")
}
