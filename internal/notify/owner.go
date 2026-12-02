package notify

import "time"

// OwnerTargets are where owner alerts go: the WhatsApp admin numbers (and the template language) and
// the alert e-mail addresses. They are read at each alert, so a change in Settings applies at once.
type OwnerTargets struct {
	WhatsApp []string
	Lang     string
	Email    []string
}

// OwnerAlerter tells the owners about something that needs a person: a payment that was not credited,
// a sign-in event, an ONU or OLT event. One alert is one WhatsApp template message per admin number and
// one e-mail per alert address, queued in the outbox with high priority. Messages never carry a secret.
type OwnerAlerter struct {
	box     *Outbox
	brand   string
	targets func() OwnerTargets
	now     func() time.Time
}

// NewOwnerAlerter sends through box (nil: alerts are dropped, as without messaging set up). brand names
// the install in the template and the e-mail subject.
func NewOwnerAlerter(box *Outbox, brand string, targets func() OwnerTargets) *OwnerAlerter {
	return &OwnerAlerter{box: box, brand: brand, targets: targets, now: time.Now}
}

// SubjectPayment is the subject of a payment that needs a person.
const SubjectPayment = "Payment needs attention"

// Payment alerts about a payment that needs a person (it was not credited, and nothing else will say so).
func (a *OwnerAlerter) Payment(msg string) { a.Alert(SubjectPayment, msg) }

// Alert queues the alert for every owner target.
func (a *OwnerAlerter) Alert(subject, msg string) {
	if a == nil || a.box == nil {
		return
	}
	live := a.targets()
	stamp := a.now().In(time.FixedZone("EAT", 3*3600)).Format("2 Jan 15:04") + " EAT"
	base := Message{Kind: KindAdminAlert, Priority: 10}
	for _, to := range live.WhatsApp {
		m := base
		m.Channel, m.To, m.Template, m.Lang = ChanWhatsApp, to, TplAdminAlert, live.Lang
		m.Params = []string{"PROBLEM", subject, a.brand, msg, stamp}
		m.Text = "PROBLEM: " + subject + "\n" + msg + "\nTime: " + stamp
		a.box.Enqueue(m)
	}
	for _, to := range live.Email {
		m := base
		m.Channel, m.To, m.Subject = ChanEmail, to, "["+a.brand+"] "+subject+": "+msg
		m.Text = msg + "\nTime: " + stamp
		a.box.Enqueue(m)
	}
}
