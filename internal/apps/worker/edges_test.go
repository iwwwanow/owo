package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

type testFeatures struct {
	err    error
	status domain.FeatureStatus
	ok     bool
}

func (f testFeatures) FeatureStatus(context.Context, string) (domain.FeatureStatus, bool, error) {
	return f.status, f.ok, f.err
}

func TestParseNameStatusDetailedErrors(t *testing.T) {
	if c, d, err := parseNameStatusDetailed(""); err != nil || c != nil || d != nil {
		t.Fatalf("empty = %v %v %v", c, d, err)
	}
	for _, raw := range []string{"\x00a\x00", "R100\x00old\x00", "R100\x00\x00new\x00", "M\x00"} {
		if _, _, err := parseNameStatusDetailed(raw); err == nil {
			t.Errorf("parseNameStatusDetailed(%q) expected error", raw)
		}
	}
}

func TestPullFiltersSensitivePaths(t *testing.T) {
	root := t.TempDir()
	runner := &fakeGitRunner{fn: func(args []string) (string, string, error) {
		if containsArg(args, "rev-parse") {
			if containsArg(args, "--verify") {
				return "old\n", "", nil
			}
			return "new\n", "", nil
		}
		if containsArg(args, "pull") {
			return "", "", nil
		}
		if containsArg(args, "diff") {
			return "M\x00.env\x00M\x00ok.txt\x00D\x00.env\x00D\x00gone.txt\x00", "", nil
		}
		return "", "", nil
	}}
	out, err := NewGitOps(runner).Pull(context.Background(), root, "repo")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Changed) != 1 || out.Changed[0] != "repo/ok.txt" || len(out.Deleted) != 1 || out.Deleted[0] != "repo/gone.txt" {
		t.Fatalf("outcome = %+v", out)
	}
}

func TestReportDeletesErrors(t *testing.T) {
	w := &GitWorker{logger: discardLogger()}
	w.reportDeletes(context.Background(), nil)
	w.core = &fakeWorkerCore{repErr: errors.New("fail")}
	w.reportDeletes(context.Background(), []string{"repo/a"})
	w.core = &fakeWorkerCore{}
	w.reportDeletes(context.Background(), []string{"repo/a"})
}

func TestPrivateWorkerFeatureGate(t *testing.T) {
	fx := newPrivateFixture(t)
	cases := []testFeatures{
		{err: errors.New("boom")},
		{ok: false},
		{ok: true, status: domain.FeatureStatus{State: domain.FeatureStateInactive, Reason: "off"}},
		{ok: true, status: domain.FeatureStatus{State: domain.FeatureStateInactive}},
		{ok: true, status: domain.FeatureStatus{State: domain.FeatureStateActive}},
	}
	for _, tc := range cases {
		w := NewPrivateWorker(PrivateOptions{UploadsDir: fx.uploads, PrivateDir: fx.private, KeysDir: fx.keys, Logger: discardLogger(), Features: tc})
		w.RunCycle(context.Background())
	}
	_ = time.Second
}
