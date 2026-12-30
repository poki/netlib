package features

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cucumber/godog"
	"github.com/poki/netlib/features/steps"
	"github.com/poki/netlib/internal/testing/browser"
)

var options = godog.Options{
	Format:    "progress",
	Paths:     []string{"."},
	Tags:      "~@wip && ~@todo",
	Randomize: -1,
	Strict:    true,
}

func init() {
	godog.BindFlags("godog.", flag.CommandLine, &options)
}

func TestFeatures(t *testing.T) {
	opts := options
	opts.TestingT = t

	if opts.Concurrency != 1 {
		t.Fatal("features share a deterministic ID generator and require -godog.concurrency=1")
	}
	if flag.NArg() > 0 {
		opts.Paths = nil
		for _, path := range flag.Args() {
			opts.Paths = append(opts.Paths, strings.TrimPrefix(path, "features/"))
		}
	}

	// Go's test cache cannot see the files Parcel reads in the subprocess.
	for _, input := range []string{"../lib", "fixtures", "../package.json", "../tsconfig.json", "../yarn.lock"} {
		if err := filepath.Walk(input, func(_ string, _ os.FileInfo, err error) error { return err }); err != nil {
			t.Fatal(err)
		}
	}

	build := exec.CommandContext(t.Context(), "yarn", "build:features")
	build.Dir = ".."
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build browser fixture: %v\n%s", err, output)
	}

	testBrowser, err := browser.StartBrowser(t.Context())
	if err != nil {
		t.Fatalf("start browser: %v", err)
	}
	defer testBrowser.Close()

	ran := false
	suite := godog.TestSuite{
		Name:    "netlib features",
		Options: &opts,

		ScenarioInitializer: func(ctx *godog.ScenarioContext) {
			// Godog registers even the scenarios filtered out by go test -run.
			ctx.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
				ran = true
				return ctx, nil
			})

			steps.InitializeScenario(ctx, testBrowser)
		},
	}

	if status := suite.Run(); status != 0 {
		t.Fatalf("Godog exited with status %d", status)
	}
	if !ran && !opts.ShowHelp && !opts.ShowStepDefinitions {
		t.Fatal("no feature scenarios matched")
	}
}
