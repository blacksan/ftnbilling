// Package chart draws the admin pages' charts as inline SVG: values in, template.HTML out. Every text
// in a chart is escaped and no chart carries script. It knows nothing of where the values come from
// (internal/metrics collects them; internal/web picks the layout and labels).
package chart

import "time"

// EAT is the zone of every time label on a chart (East Africa Time, no daylight saving).
var EAT = time.FixedZone("EAT", 3*3600)
