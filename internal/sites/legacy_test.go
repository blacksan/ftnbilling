package sites

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"ispbill/internal/objname"
	"ispbill/internal/store"
)

const legacyStart = "# Routers set up before the rename to Odin names"

// withoutLegacyBlock is the script without its legacy-removal block (which names the earlier generation's
// objects on purpose).
func withoutLegacyBlock(t *testing.T, s string) string {
	t.Helper()
	i := strings.Index(s, legacyStart)
	if i < 0 {
		t.Fatal("the script has no legacy-removal block")
	}
	j := strings.Index(s[i:], "\n} on-error={}\n")
	if j < 0 {
		t.Fatal("the legacy-removal block has no end")
	}
	return s[:i] + s[i+j+len("\n} on-error={}\n"):]
}

func legacyBlock(t *testing.T, s string) string {
	t.Helper()
	i := strings.Index(s, legacyStart)
	j := strings.Index(s[i:], "\n} on-error={}\n")
	return s[i : i+j]
}

func goldenScripts(t *testing.T) map[string]string {
	t.Helper()
	out := bootstrapVariants(t)
	files, _ := filepath.Glob(filepath.Join("testdata", "bootstrap_*.rsc"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[f] = string(b)
	}
	if len(files) < 10 {
		t.Fatalf("only %d golden scripts", len(files))
	}
	return out
}

// (1) Outside the legacy-removal block a setup script names no object of the earlier generation: "ftn" is left
// only in the guard's pattern that recognises both generations, and in its own # comments.
func TestSetupScriptHasNoLegacyNameOutsideTheLegacyBlock(t *testing.T) {
	for name, s := range goldenScripts(t) {
		rest := strings.ReplaceAll(withoutLegacyBlock(t, s), objname.OursRE, "")
		for i, l := range strings.Split(rest, "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), "#") {
				continue
			}
			if strings.Contains(strings.ToLower(l), objname.LegacyTag) {
				t.Errorf("%s line %d: %s", name, i+1, l)
			}
		}
	}
	for _, s := range []string{ResetStubScript, BootstrapCommand("https://billing.example.co.ke", "tok", true)} {
		s = strings.ReplaceAll(strings.ReplaceAll(s, LegacySetupFile, ""), LegacyResetFile, "")
		if strings.Contains(strings.ToLower(s), objname.LegacyTag) {
			t.Errorf("legacy name in %q", s)
		}
	}
	if !strings.Contains(BootstrapCommand("https://b.example", "tok", true), `/file/remove [/file/find where name="`+LegacySetupFile+`"]`) {
		t.Error("the paste line does not remove the setup file of before the rename")
	}
}

// (2) The legacy-removal block lists exactly what the generator of before the rename wrote, read from its own
// output for every golden layout (testdata/legacy): every comment, every name, every menu it wrote a comment in.
func TestLegacyListIsWhatTheOldGeneratorWrote(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("testdata", "legacy", "bootstrap_*.rsc"))
	if len(files) < 10 {
		t.Fatalf("only %d old scripts", len(files))
	}
	comments, names, menus := map[string]bool{}, map[string]bool{}, map[string]bool{}
	reComment := regexp.MustCompile(`comment="(ftn: [^"]*)"`)
	reName := regexp.MustCompile(`(?:^|[\s="])((?:wg-)?ftn(?:-[\w.-]+)?)(?:[\s";\]]|$)`)
	reMenu := regexp.MustCompile(`(?m)^\s*(?::do \{ )?(/[a-z0-9/-]+) add [^\n]*comment="ftn: `)
	dynamic := regexp.MustCompile(`^ftn: admin allow (\d|billing\.example)`) // the server's own address or name
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		for _, m := range reComment.FindAllStringSubmatch(s, -1) {
			if !dynamic.MatchString(m[1]) {
				comments[m[1]] = true
			}
		}
		for _, l := range strings.Split(s, "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), "#") {
				continue
			}
			for _, m := range reName.FindAllStringSubmatch(l, -1) {
				if m[1] != "ftn" { // the bare tag of the comment pattern
					names[m[1]] = true
				}
			}
		}
		for _, m := range reMenu.FindAllStringSubmatch(s, -1) {
			menus[m[1]] = true
		}
	}
	// The old fixtures name their API user "ispbill"; the old default was ftn-api.
	names[LegacyDefaultUser] = true

	got := map[string]bool{}
	for _, c := range LegacyComments() {
		got[c] = true
	}
	same(t, "comments", got, comments)

	ln := legacyObjectNames()
	got = map[string]bool{}
	for _, l := range [][]string{ln.Pools, ln.DHCPServers, ln.DHCPOptions, ln.AddressLists, ln.WireGuard, ln.Users, ln.Files} {
		for _, n := range l {
			got[n] = true
		}
	}
	same(t, "names", got, names)

	for m := range menus {
		found := false
		for _, x := range legacyCommentMenus {
			found = found || x == m
		}
		if !found {
			t.Errorf("the old generator wrote commented rows in %s, which the block does not clean", m)
		}
	}

	// And the rendered block carries them all.
	blk := legacyBlock(t, goldenScripts(t)["dhcp"])
	for c := range comments {
		if !strings.Contains(blk, `"`+rq(c)+`"`) {
			t.Errorf("block lacks %q", c)
		}
	}
	for n := range names {
		if !strings.Contains(blk, `"`+n+`"`) {
			t.Errorf("block lacks %q", n)
		}
	}
	if strings.Contains(blk, "~") {
		t.Error("the legacy block matches by pattern; it must name every object exactly")
	}
}

func same(t *testing.T, what string, got, want map[string]bool) {
	t.Helper()
	var extra, missing []string
	for k := range got {
		if !want[k] {
			extra = append(extra, k)
		}
	}
	for k := range want {
		if !got[k] {
			missing = append(missing, k)
		}
	}
	sort.Strings(extra)
	sort.Strings(missing)
	if len(extra)+len(missing) > 0 {
		t.Errorf("%s: listed but never written %q; written but not listed %q", what, extra, missing)
	}
}

// (3) A router that still has the names of before the rename: the checks say "Rename to Odin names: re-run
// setup", offer no other fix, and the server writes nothing. Once the set-up is run again (the router has the
// Odin names) the layout check is clean.
func TestLegacyRouterNeedsSetupRerun(t *testing.T) {
	f, s, m := checkRig(t)
	ctx := context.Background()
	rename := func(from, to string) {
		for _, r := range m.Table("/interface/bridge") {
			if r["comment"] == from+": customer bridge" {
				m.SetRow(ctx, "/interface/bridge", r[".id"], map[string]string{"comment": to + ": customer bridge"})
			}
		}
		for _, r := range m.Table("/ip/dhcp-server") {
			if r["name"] == from+"-dhcp" {
				m.SetRow(ctx, "/ip/dhcp-server", r[".id"], map[string]string{"name": to + "-dhcp"})
			}
		}
	}
	rename(objname.Tag, objname.LegacyTag)
	c, err := f.m.Checks(ctx, s.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	lay, _ := c.Item(CheckLayout)
	if c.Layout != LayoutOld || lay.Status != StatusFail || lay.Fix.Label != RenameLabel || lay.Fix.Kind != FixManual ||
		!strings.HasPrefix(lay.Detail, RenameLabel) {
		t.Fatalf("layout %s: %+v", c.Layout, lay)
	}
	for _, it := range c.Items {
		if it.ID != CheckLayout && it.Fix.Kind != FixNone {
			t.Errorf("%s offers a fix on a router that must be set up again: %+v", it.ID, it.Fix)
		}
	}
	m.ResetWrites()
	if _, err := f.m.ApplyFix(ctx, s.ID, CheckDHCP, false, store.RoleOperator); err == nil {
		t.Error("a fix ran on a router with the names of before the rename")
	}
	if m.Writes() != 0 {
		t.Errorf("%d writes to a legacy router", m.Writes())
	}

	rename(objname.LegacyTag, objname.Tag) // what the re-run setup leaves
	c, err = f.m.Checks(ctx, s.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if lay, _ := c.Item(CheckLayout); c.Layout != LayoutV5 || lay.Status != StatusOK {
		t.Fatalf("after the re-run: %s %+v", c.Layout, lay)
	}
}

// The script's header and refusal text name the install (cfg.BrandName), made safe for a script line.
func TestBootstrapNamesTheBrand(t *testing.T) {
	in := benchInput(benchSite())
	in.Brand = "Odin Connect\n\"$[x]é"
	out, err := RenderBootstrap(in)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.HasPrefix(s, "# Odin Connectx: bootstrap script for") || !strings.Contains(s, "set up by the Odin Connectx set-up script") {
		t.Fatalf("%.200s", s)
	}
}

// OLT management on a router not yet set up again: its "ftn: oltm" rows are not taken for someone else's
// address; the server refuses with ErrLegacyNames and writes nothing.
func TestEnsureOLTMgmtOnALegacyRouterWritesNothing(t *testing.T) {
	f, s, m := portsRig(t)
	setOLTPort(t, f, s.ID, "ether5")
	m.SeedRow("/ip/address", R{"address": "192.168.8.1/24", "interface": "ether5", "comment": objname.LegacyComment + "oltm address"})
	m.ResetWrites()
	if err := f.m.EnsureOLTMgmt(context.Background(), s.ID, "system"); !errors.Is(err, objname.ErrLegacyNames) {
		t.Fatalf("err %v", err)
	}
	if m.Writes() != 0 {
		t.Fatalf("%d writes", m.Writes())
	}
}

// Every line of the legacy block is short (RouterOS /import line lengths are not documented).
func TestLegacyBlockLinesAreShort(t *testing.T) {
	for _, l := range strings.Split(legacyBlock(t, goldenScripts(t)["dhcp"]), "\n") {
		if len(l) > 500 {
			t.Errorf("%d characters: %.80s...", len(l), l)
		}
	}
}
