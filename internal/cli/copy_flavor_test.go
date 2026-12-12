package cli

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Feature 007 T030: copy carries flavors and yolo within a harness; across harnesses
// flavors are left out and yolo is carried only where the target takes it (FR-023).

func copySource(t *testing.T) {
	t.Helper()
	flavorSetup(t)
	mustCLI(t, "edit", "claude/work", "--yolo")
	mustCLI(t, "flavor", "add", "claude/work", "deep", "--model", "opus", "--effort", "high", "--env-literal", "A=1")
	mustCLI(t, "flavor", "add", "claude/work", "careful", "--no-yolo")
}

func TestCopySameHarnessCarriesFlavors(t *testing.T) {
	copySource(t)
	mustCLI(t, "copy", "claude/work", "claude/twin")
	src, dst := loadProfile(t, "claude", "work"), loadProfile(t, "claude", "twin")
	// Review R-13: every flavor field arrives, not only the count.
	if !dst.Yolo || len(dst.Flavors) != 2 || !reflect.DeepEqual(dst.Flavors, src.Flavors) {
		t.Fatalf("target = yolo %v, flavors %+v, want the source's %+v", dst.Yolo, dst.Flavors, src.Flavors)
	}
	// A deep copy: changing the target's flavor leaves the source alone.
	mustCLI(t, "flavor", "edit", "claude/twin", "deep", "--effort", "low", "--unset-env", "A")
	mustCLI(t, "flavor", "edit", "claude/twin", "careful", "--yolo")
	src = loadProfile(t, "claude", "work")
	deep, _ := src.Flavor("deep")
	careful, _ := src.Flavor("careful")
	if deep.Effort != "high" || len(deep.Env) != 1 || careful.Yolo == nil || *careful.Yolo {
		t.Errorf("editing the copy changed the source: deep %+v careful %+v", deep, careful)
	}
}

func TestCopyCrossHarnessFlavorsAndYolo(t *testing.T) {
	copySource(t)
	out := mustCLI(t, "copy", "claude/work", "codex/twin")
	if !strings.Contains(out, "  yolo carried: on codex it skips every approval and runs without the sandbox\n") {
		t.Errorf("copy output lacks the yolo line:\n%s", out)
	}
	// Review R-13: the exact dropped line (model, auth kind and variables do not fit
	// the other harness either).
	if !strings.Contains(out, "\n  dropped settings: model, auth, extra_env, flavors\n") {
		t.Errorf("copy output lacks the dropped settings line with flavors:\n%s", out)
	}
	dst := loadProfile(t, "codex", "twin")
	if !dst.Yolo || len(dst.Flavors) != 0 {
		t.Errorf("codex target = yolo %v, flavors %+v", dst.Yolo, dst.Flavors)
	}

	js := mustCLI(t, "copy", "claude/work", "opencode/twin", "--json")
	var rep struct {
		DroppedSettings []string `json:"dropped_settings"`
		YoloCarried     bool     `json:"yolo_carried"`
	}
	if err := json.Unmarshal([]byte(js), &rep); err != nil {
		t.Fatalf("%v\n%s", err, js)
	}
	if !slices.Contains(rep.DroppedSettings, "flavors") || !slices.Contains(rep.DroppedSettings, "yolo") || rep.YoloCarried {
		t.Errorf("opencode copy report = %+v", rep)
	}
	if p := loadProfile(t, "opencode", "twin"); p.Yolo || len(p.Flavors) != 0 {
		t.Errorf("opencode target = yolo %v, flavors %+v", p.Yolo, p.Flavors)
	}

	js = mustCLI(t, "copy", "claude/work", "codex/third", "--json")
	rep.DroppedSettings, rep.YoloCarried = nil, false
	if err := json.Unmarshal([]byte(js), &rep); err != nil {
		t.Fatal(err)
	}
	if !rep.YoloCarried || slices.Contains(rep.DroppedSettings, "yolo") || !slices.Contains(rep.DroppedSettings, "flavors") {
		t.Errorf("codex copy report = %+v", rep)
	}
}

// A cross-harness copy onto an existing target keeps the target's own yolo and
// flavors, like its model, and reports the source's yolo as left out.
func TestCopyCrossHarnessOntoExistingKeepsYolo(t *testing.T) {
	copySource(t)
	mustCLI(t, "add", "codex/target", "--yolo")
	mustCLI(t, "flavor", "add", "codex/target", "own", "--effort", "low")
	mustCLI(t, "edit", "claude/work", "--no-yolo")
	mustCLI(t, "copy", "claude/work", "codex/target", "--overwrite", "--yes")
	dst := loadProfile(t, "codex", "target")
	if !dst.Yolo || len(dst.Flavors) != 1 || dst.Flavors[0].Name != "own" {
		t.Errorf("overwritten target: yolo %v, flavors %+v", dst.Yolo, dst.Flavors)
	}
	mustCLI(t, "edit", "claude/work", "--yolo")
	mustCLI(t, "edit", "codex/target", "--no-yolo")
	out, _, err := runCLISplit(t, "copy", "claude/work", "codex/target", "--overwrite", "--yes", "--json")
	if err != nil {
		t.Fatalf("copy --json: %v", err)
	}
	var r copyReportJSON
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("copy --json: %v\n%s", err, out)
	}
	if r.YoloCarried || !slices.Contains(r.DroppedSettings, "yolo") || loadProfile(t, "codex", "target").Yolo {
		t.Errorf("report %+v: the existing target's yolo must stay and the source's be reported as left out", r)
	}
}
