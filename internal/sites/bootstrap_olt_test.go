package sites

import (
	"strings"
	"testing"

	"ispbill/internal/store"
)

// A rebuilt router reaches the OLT again with no second paste: the OLT network is part of the script.
func TestBootstrapBuildsTheOLTNetworkAgain(t *testing.T) {
	s := benchSite()
	s.ONUMgmtN = 1
	in := benchInput(s)
	in.OLTs, in.OLTVLAN = []OLTTarget{{IP: "10.7.1.2", Proto: "ssh", Port: 22}}, 98
	out, err := RenderBootstrap(in)
	if err != nil {
		t.Fatal(err)
	}
	txt := string(out)
	pos := -1
	for _, want := range []string{
		"/interface/vlan add name=vlan98-olt vlan-id=98 interface=" + ONUMgmtParent(in.Site) + " arp=enabled",
		"/ip/address add address=10.7.1.1/29 interface=vlan98-olt",
		"src-address=10.99.0.1 dst-address=10.7.1.2 dst-port=22",
		"chain=forward action=drop in-interface=vlan98-olt",
		"chain=forward action=drop out-interface=vlan98-olt",
		`comment="` + wgNoFwdIn + `"`,
		"chain=input action=drop in-interface=vlan98-olt",
		`comment="` + inputDropRest + `"`,
		"dst-port=22002 to-addresses=10.7.1.2 to-ports=22",
	} {
		i := strings.Index(txt, want)
		if i < 0 {
			t.Fatalf("missing: %s", want)
		}
		if i < pos {
			t.Errorf("out of order: %s", want)
		}
		pos = i
	}
	in.OLTs = nil
	if out, _ = RenderBootstrap(in); strings.Contains(string(out), "vlan98-olt") {
		t.Error("the OLT network is made with no OLT on it")
	}
}

func TestOLTTargetsOfARouter(t *testing.T) {
	s := store.Site{ID: "s1", ONUMgmtN: 1}
	d := &store.Data{Sites: map[string]store.Site{"s1": s}, Equipment: map[string]store.Equipment{
		"a": {ID: "a", Kind: store.KindOLT, SiteID: "s1", Name: "A", MgmtIP: "10.7.1.2"},
		"b": {ID: "b", Kind: store.KindOLT, SiteID: "s1", Name: "B", MgmtIP: "192.168.8.200"},
		"c": {ID: "c", Kind: store.KindOLT, SiteID: "s2", Name: "C", MgmtIP: "10.7.1.3"},
	}}
	got, vlan := oltTargets(d, s)
	if vlan != 98 || len(got) != 1 || got[0].IP != "10.7.1.2" || got[0].Port != 22 {
		t.Fatalf("%+v vlan %d", got, vlan)
	}
}

func TestPasteHintTellsToAnswerTheResetQuestion(t *testing.T) {
	if h := PasteAdminHint(benchSite()); !strings.Contains(h, "Reset anyway? [y/N]") || !strings.Contains(h, "type y") {
		t.Fatal(h)
	}
}
