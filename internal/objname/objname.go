// Package objname is the one place that names what the server creates on network devices: RouterOS
// objects (address lists, DHCP servers and pools, queues, interfaces, users, script files, and the
// comment tag every rule and row carries), the TR-069 ACS's names on ONUs and the profile it puts on
// OLTs. Every generator, check, auto-fix and parser builds its names from these constants.
//
// The tag was "ftn" until the rename to Odin; routers built before it still carry the Legacy names.
// Only the legacy clean-up (the setup script's removal block, the "re-run setup" check) uses those.
package objname

import "errors"

const (
	// Tag starts every name and comment the server writes on a device.
	Tag = "odin"
	// Comment starts the comment of every rule and row: "odin: forward est/rel".
	Comment = Tag + ": "
	// Name starts object names: address lists, DHCP servers and pools, queues, users, files ("odin-dhcp").
	Name = Tag + "-"
	// Under starts names that use an underscore (OLT profiles: "odin_pri").
	Under = Tag + "_"
	// Acct starts the comment of a house's lease and queue: "odin:acct:K7Q2MX Flat 3B".
	Acct = Tag + ":acct:"
	// CommentRE matches the comment of anything the current generator made (RouterOS regex).
	CommentRE = "^" + Tag + ":"
)

// The names of routers built before the rename. A router that still has any of these has not been set up
// again since; its setup re-run removes them.
const (
	LegacyTag     = "ftn"
	LegacyComment = LegacyTag + ": "
	LegacyName    = LegacyTag + "-"
	LegacyUnder   = LegacyTag + "_"
	LegacyAcct    = LegacyTag + ":acct:"
	// OursRE matches a comment of either generation (the setup script's "already set up" guard).
	OursRE = "^(" + Tag + "|" + LegacyTag + "):"
)

// ErrLegacyNames means the router still carries the names of before the rename: nothing is written to it
// until its setup is run again ("Rename to Odin names: re-run setup").
var ErrLegacyNames = errors.New("the router still has the names of before the rename to Odin names: re-run its setup")
