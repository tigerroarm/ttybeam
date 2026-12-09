package share

import (
	"reflect"
	"testing"

	"github.com/tigerroarm/ttybeam/internal/wave"
)

func TestWaveEmbedJoinURLKeepsSecretFragment(t *testing.T) {
	t.Parallel()

	got, err := waveEmbedJoinURL("https://ttybeam.pages.dev/t/room123#k=out&i=in")
	if err != nil {
		t.Fatalf("waveEmbedJoinURL: %v", err)
	}
	want := "https://ttybeam.pages.dev/t/room123?embed=wave#k=out&i=in"
	if got != want {
		t.Fatalf("join URL = %q, want %q", got, want)
	}
}

func TestWaveEmbedJoinURLRejectsNonWebURL(t *testing.T) {
	t.Parallel()

	if _, err := waveEmbedJoinURL("file:///tmp/viewer.html#k=out"); err == nil {
		t.Fatal("file URL was accepted")
	}
}

func TestWaveEmbedJoinURLRejectsMissingKey(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{
		"https://ttybeam.pages.dev/t/room123",
		"https://ttybeam.pages.dev/t/room123#i=in",
		"https://ttybeam.pages.dev/t/room123#k=",
	} {
		if _, err := waveEmbedJoinURL(raw); err == nil {
			t.Fatalf("URL without an output key was accepted: %s", raw)
		}
	}
}

func TestResolveWaveWorkspaceUsesCurrentBlock(t *testing.T) {
	t.Parallel()

	blocks := []wave.Block{
		{BlockID: "other", WorkspaceID: "workspace-a"},
		{BlockID: "current", WorkspaceID: "workspace-b"},
	}
	workspaceID, filtered, err := resolveWaveWorkspace(blocks, "", "current")
	if err != nil {
		t.Fatalf("resolveWaveWorkspace: %v", err)
	}
	if workspaceID != "workspace-b" {
		t.Fatalf("workspace = %q", workspaceID)
	}
	if len(filtered) != 1 || filtered[0].BlockID != "current" {
		t.Fatalf("filtered blocks = %+v", filtered)
	}
}

func TestResolveWaveWorkspaceRejectsAmbiguousWorkspace(t *testing.T) {
	t.Parallel()

	blocks := []wave.Block{
		{BlockID: "one", WorkspaceID: "workspace-a"},
		{BlockID: "two", WorkspaceID: "workspace-b"},
	}
	if _, _, err := resolveWaveWorkspace(blocks, "", ""); err == nil {
		t.Fatal("ambiguous workspace was accepted")
	}
}

func TestResolveWaveWorkspaceHonorsExplicitWorkspace(t *testing.T) {
	t.Parallel()

	blocks := []wave.Block{
		{BlockID: "one", WorkspaceID: "workspace-a"},
		{BlockID: "two", WorkspaceID: "workspace-b"},
		{BlockID: "legacy"},
	}
	workspaceID, filtered, err := resolveWaveWorkspace(blocks, "workspace-b", "")
	if err != nil {
		t.Fatalf("resolveWaveWorkspace: %v", err)
	}
	if workspaceID != "workspace-b" {
		t.Fatalf("workspace = %q", workspaceID)
	}
	got := []string{filtered[0].BlockID, filtered[1].BlockID}
	want := []string{"two", "legacy"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("filtered blocks = %v, want %v", got, want)
	}
}

func TestTabIDForBlockFindsCurrentBridgePane(t *testing.T) {
	t.Parallel()

	blocks := []wave.Block{
		{BlockID: "other", TabID: "tab-other"},
		{BlockID: "bridge", TabID: "tab-current"},
	}
	if got := tabIDForBlock(blocks, "bridge"); got != "tab-current" {
		t.Fatalf("tab ID = %q", got)
	}
}

func TestTitleForBlockFollowsLocale(t *testing.T) {
	t.Setenv("TTYBEAM_LANG", "zh_CN.UTF-8")

	bridge := &waveBridge{tabNames: map[string]string{}}
	got := bridge.titleForBlock(wave.Block{BlockID: "block-123456789", TabID: "missing"})
	if got != "Wave 终端 · block-12" {
		t.Fatalf("title = %q, want %q", got, "Wave 终端 · block-12")
	}
}
