package notify

import (
	"reflect"
	"testing"
)

// One owner alert is one WhatsApp template message per admin number and one e-mail per alert address,
// in the exact wording the web layer used to build (it moved here from internal/web/alert.go).
func TestOwnerAlerterMessages(t *testing.T) {
	c := &clock{t: noon()}
	b := newBox(t, c, &fake{}, nil)
	targets := OwnerTargets{WhatsApp: []string{"254700111222", "254700333444"}, Lang: "en", Email: []string{"ops@ftn.example"}}
	a := NewOwnerAlerter(b, "Odin Connect", func() OwnerTargets { return targets })
	a.now = c.Now
	a.Payment("M-Pesa payment RKT1 (KES 50) was NOT credited")
	got := b.List(Filter{})
	if len(got) != 3 {
		t.Fatalf("%d messages: %+v", len(got), got)
	}
	byTo := map[string]Message{}
	for _, m := range got {
		byTo[m.To] = m
		if m.Kind != KindAdminAlert || m.Priority != 10 {
			t.Errorf("kind/priority: %+v", m)
		}
	}
	wa := byTo["254700111222"]
	if wa.Channel != ChanWhatsApp || wa.Template != TplAdminAlert || wa.Lang != "en" ||
		!reflect.DeepEqual(wa.Params, []string{"PROBLEM", "Payment needs attention", "Odin Connect", "M-Pesa payment RKT1 (KES 50) was NOT credited", "18 Nov 12:00 EAT"}) ||
		wa.Text != "PROBLEM: Payment needs attention\nM-Pesa payment RKT1 (KES 50) was NOT credited\nTime: 18 Nov 12:00 EAT" {
		t.Errorf("whatsapp: %+v", wa)
	}
	em := byTo["ops@ftn.example"]
	if em.Channel != ChanEmail || em.Subject != "[Odin Connect] Payment needs attention: M-Pesa payment RKT1 (KES 50) was NOT credited" ||
		em.Text != "M-Pesa payment RKT1 (KES 50) was NOT credited\nTime: 18 Nov 12:00 EAT" {
		t.Errorf("e-mail: %+v", em)
	}
	// No outbox: nothing, no panic.
	NewOwnerAlerter(nil, "x", func() OwnerTargets { return targets }).Alert("s", "m")
	var nilA *OwnerAlerter
	nilA.Alert("s", "m")
}
