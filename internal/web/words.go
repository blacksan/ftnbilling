package web

import (
	"strings"

	"ispbill/internal/ident"
	"ispbill/internal/notify"
	"ispbill/internal/sites"
	"ispbill/internal/store"
)

// Plain words for internal codes the admin pages would otherwise print.

// identTitle is the heading of an identity class as the web pages say it; the API keeps the reconciler's own.
func identTitle(class, title string) string {
	if class == string(ident.ClassUnknown) {
		return "Contacted, not in the register"
	}
	return title
}

// identWord says an ONU's identity progress (store.Ident*) in words.
func identWord(s string) string {
	switch s {
	case store.IdentDiscovered:
		return "Seen on the OLT"
	case store.IdentAuthorised:
		return "Authorised"
	case store.IdentContacted:
		return "Contacted"
	case store.IdentLinked:
		return "Linked"
	case store.IdentProvisioned:
		return "Set up"
	case store.IdentConfirmed:
		return "Confirmed"
	}
	return statusLabel(s)
}

// splitFindings puts what the last read said about SNMP and Telnet in their own rows of the OLT status card; the rest
// stay warnings.
func splitFindings(all []string) (snmp, telnet, rest []string) {
	for _, f := range all {
		switch {
		case strings.HasPrefix(f, "SNMP"):
			snmp = append(snmp, f)
		case strings.HasPrefix(f, "Telnet"):
			telnet = append(telnet, f)
		default:
			rest = append(rest, f)
		}
	}
	return snmp, telnet, rest
}

// msgKindName names a message kind.
func msgKindName(k string) string {
	switch k {
	case notify.KindAdminAlert:
		return "Owner alert"
	case notify.KindReply:
		return "Reply"
	case notify.KindTest:
		return "Test"
	}
	return statusLabel(k)
}

// templateName names a WhatsApp template; the code itself stays in a title attribute.
func templateName(t string) string {
	if t == notify.TplAdminAlert {
		return "Owner alert"
	}
	return statusLabel(strings.TrimPrefix(t, "ftn_"))
}

// phoneList writes a comma-separated list of numbers the way people read them.
func phoneList(v string) string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, displayPhone(p))
		}
	}
	return strings.Join(out, ", ")
}

// browserName turns a user agent into "Chrome on Windows"; "Unknown browser" when it names none we know.
func browserName(ua string) string {
	has := func(s string) bool { return strings.Contains(ua, s) }
	var b string
	switch { // the order matters: every Chromium browser also says Chrome and Safari
	case has("Edg/") || has("EdgA/") || has("EdgiOS/"):
		b = "Edge"
	case has("OPR/") || has("Opera"):
		b = "Opera"
	case has("SamsungBrowser/"):
		b = "Samsung Internet"
	case has("Firefox/") || has("FxiOS/"):
		b = "Firefox"
	case has("Chrome/") || has("CriOS/"):
		b = "Chrome"
	case has("Safari/") && has("Version/"):
		b = "Safari"
	default:
		return "Unknown browser"
	}
	switch {
	case has("Android"):
		return b + " on Android"
	case has("iPhone"):
		return b + " on iPhone"
	case has("iPad"):
		return b + " on iPad"
	case has("Windows"):
		return b + " on Windows"
	case has("CrOS"):
		return b + " on ChromeOS"
	case has("Mac OS X") || has("Macintosh"):
		return b + " on macOS"
	case has("Linux"):
		return b + " on Linux"
	}
	return b
}

// boundWord says how an ONU came to be linked to its register item (store.Bound*).
func boundWord(b string) string {
	switch b {
	case store.BoundExact:
		return "matched by the exact serial"
	case store.BoundOwner:
		return "linked by the owner"
	}
	return statusLabel(b)
}

// stepName is a router set-up step in the words of the progress row (the API keeps the longer titles).
func stepName(key, title string) string {
	switch key {
	case sites.StepFetched:
		return "Paste the line"
	case sites.StepTunnel:
		return "Tunnel up"
	case sites.StepLogin:
		return "Server logs in"
	case sites.StepChecks:
		return "Checks green"
	}
	return title
}
