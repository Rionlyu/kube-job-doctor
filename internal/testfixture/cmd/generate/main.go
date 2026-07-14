// Command generate rewrites Job Doctor's synthetic snapshots and goldens.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	"github.com/Rionlyu/kube-job-doctor/internal/diagnose"
	"github.com/Rionlyu/kube-job-doctor/internal/report"
	snapshotio "github.com/Rionlyu/kube-job-doctor/internal/snapshot"
	"github.com/Rionlyu/kube-job-doctor/internal/testfixture"
)

func main() {
	root := flag.String("root", ".", "repository root")
	check := flag.Bool("check", false, "verify checked-in fixtures without writing")
	write := flag.Bool("write", false, "rewrite checked-in fixtures")
	flag.Parse()
	if *check == *write {
		_, _ = fmt.Fprintln(os.Stderr, "exactly one of --check or --write is required")
		os.Exit(2)
	}
	if err := generate(*root, *write); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate(root string, write bool) error {
	scenarios, err := testfixture.Scenarios()
	if err != nil {
		return err
	}
	for _, scenario := range scenarios {
		directory := filepath.Join(root, "testdata", "scenarios", scenario.Name)
		if write {
			if err := os.MkdirAll(directory, 0o755); err != nil {
				return fmt.Errorf("create %s: %w", directory, err)
			}
		}
		snapshotJSON, err := snapshotio.Marshal(scenario.Snapshot)
		if err != nil {
			return fmt.Errorf("marshal %s snapshot: %w", scenario.Name, err)
		}
		diagnosis, err := diagnose.Diagnose(context.Background(), scenario.Snapshot, diagnose.Options{
			Source:      v1alpha1.DiagnosisSourceSnapshot,
			ToolVersion: testfixture.GoldenToolVersion,
		})
		if err != nil {
			return fmt.Errorf("diagnose %s: %w", scenario.Name, err)
		}
		diagnosisJSON, err := report.RenderJSON(diagnosis)
		if err != nil {
			return fmt.Errorf("render %s JSON: %w", scenario.Name, err)
		}
		diagnosisText, err := report.RenderText(diagnosis)
		if err != nil {
			return fmt.Errorf("render %s text: %w", scenario.Name, err)
		}
		readme := fmt.Sprintf(
			"# %s\n\n%s\n\n## Reproduce\n\n```sh\njob-doctor explain --snapshot testdata/scenarios/%s/snapshot.json\n```\n\n## Expected diagnosis\n\n- Provenance: `%s`\n- Outcome: `%s`\n- Stage: `%s`\n- Primary reason: `%s`\n- Confidence: `%s`\n\nThe snapshot's allowlisted conditions, relationships, Pod status, and Events are the only evidence used to derive this result.\n\nThis fixture is synthetic, was created from project-owned sanitized types, and is not a production incident. It contains no customer or production-cluster data.\n",
			scenario.Name,
			scenario.Summary,
			scenario.Name,
			scenario.Provenance,
			scenario.ExpectedOutcome,
			scenario.ExpectedStage,
			scenario.ExpectedReason,
			scenario.ExpectedConfidence,
		)
		files := []struct {
			name string
			data []byte
		}{
			{name: "README.md", data: []byte(readme)},
			{name: "snapshot.json", data: snapshotJSON},
			{name: "diagnosis.json", data: diagnosisJSON},
			{name: "diagnosis.txt", data: diagnosisText},
		}
		for _, file := range files {
			path := filepath.Join(directory, file.name)
			if write {
				if err := os.WriteFile(path, file.data, 0o644); err != nil {
					return fmt.Errorf("write %s/%s: %w", scenario.Name, file.name, err)
				}
				continue
			}
			actual, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("read %s/%s: %w", scenario.Name, file.name, err)
			}
			if !bytes.Equal(actual, file.data) {
				return fmt.Errorf("fixture %s/%s is stale; run generator with --write", scenario.Name, file.name)
			}
		}
	}
	return nil
}
