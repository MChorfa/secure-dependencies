package main

import "main/internal/dagger"

// buildAnalysisContainer creates a fresh, isolated Python container for one
// dep_review.py invocation. Each call produces a new container; Dagger's
// layer cache means repeated calls for the same image/scripts are fast,
// but state is never shared between invocations.
//
// The container structure:
//   /project  : project directory (read-only mount)
//   /scripts  : references/scripts/ (read-only mount)
//   /session  : session JSON (written by Init / prior Review)
//   /output   : signals.txt and other dep_review.py output
func buildAnalysisContainer(projectDir *dagger.Directory, scripts *dagger.Directory) *dagger.Container {
	return dag.Container().
		From("python:3.12-slim").
		WithMountedDirectory("/project", projectDir).
		WithMountedDirectory("/scripts", scripts).
		WithMountedCache("/root/.cache/pip", dag.CacheVolume("dep-analysis-pip")).
		WithDirectory("/session", dag.Directory()).
		WithDirectory("/output", dag.Directory()).
		WithWorkdir("/project")
}
