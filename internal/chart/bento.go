package chart

import (
	"fmt"
	"html/template"
	"math"
	"strings"
)

// Charts for the Overview's bento cards. They fill their card at any width: the plot is an SVG drawn
// with preserveAspectRatio="none" (strokes keep their width through vector-effect), and every text
// (axis labels, ticks) is HTML around it, so nothing is stretched. Like the other small charts they
// carry no colour: app.css colours them by class, so one drawing works in light and dark.

// smooth is a path through pts with horizontal-tangent cubic segments (a calm curve that never
// overshoots between two points).
func smooth(pts [][2]float64) string {
	var d strings.Builder
	for i, p := range pts {
		if i == 0 {
			fmt.Fprintf(&d, "M%.1f %.1f", p[0], p[1])
			continue
		}
		q := pts[i-1]
		mx := (q[0] + p[0]) / 2
		fmt.Fprintf(&d, "C%.1f %.1f %.1f %.1f %.1f %.1f", mx, q[1], mx, p[1], p[0], p[1])
	}
	return d.String()
}

// runs splits a series into its unbroken stretches of finite values (index, value).
func runs(vals []float64) [][]int {
	var out [][]int
	var cur []int
	for i, v := range vals {
		if !finite(v) {
			if len(cur) > 0 {
				out = append(out, cur)
				cur = nil
			}
			continue
		}
		cur = append(cur, i)
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// RollingAvg is the trailing mean over up to n values (fewer at the start), the "7-day average" line.
func RollingAvg(vals []float64, n int) []float64 {
	out := make([]float64, len(vals))
	for i := range vals {
		lo := i - n + 1
		if lo < 0 {
			lo = 0
		}
		var s float64
		for _, v := range vals[lo : i+1] {
			s += v
		}
		out[i] = s / float64(i+1-lo)
	}
	return out
}

// RevenueBars draws money per period as gold columns, the last one (today, this month) at full
// strength and the rest softer, with an optional trailing average line over avg periods (0 = none).
// Each column carries its Hint as a tooltip. An empty list draws nothing.
func RevenueBars(bars []VBar, avg int, label string) template.HTML {
	if len(bars) == 0 {
		return ""
	}
	const W, H, gap = 430.0, 170.0, 4.0
	n := float64(len(bars))
	bw := (W - gap*(n-1)) / n
	max := 0.0
	vals := make([]float64, len(bars))
	for i, b := range bars {
		vals[i] = math.Max(b.Value, 0)
		max = math.Max(max, vals[i])
	}
	if max <= 0 {
		max = 1
	}
	y := func(v float64) float64 { return H - math.Max(2, v/max*(H-6)) }
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="rbars" viewBox="0 0 %.0f %.0f" preserveAspectRatio="none" role="img" aria-label="%s">`, W, H, esc(label))
	for i, v := range bars {
		cls := "b"
		if i == len(bars)-1 {
			cls = "b now"
		}
		x := float64(i) * (bw + gap)
		top := y(vals[i])
		fmt.Fprintf(&b, `<rect class="%s" x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%.1f"><title>%s</title></rect>`, cls, x, top, bw, H-top, math.Min(bw/2, 5), esc(v.Hint))
	}
	if avg > 1 && len(bars) > 1 {
		a := RollingAvg(vals, avg)
		pts := make([][2]float64, len(a))
		for i, v := range a {
			pts[i] = [2]float64{float64(i)*(bw+gap) + bw/2, y(v)}
		}
		fmt.Fprintf(&b, `<path class="avg" d="%s" vector-effect="non-scaling-stroke"/>`, smooth(pts))
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

// DayOpts configures DayChart: values per EAT hour of today (index 0 is 00:00 to 01:00), NaN for an
// hour with no reading or still to come.
type DayOpts struct {
	A, B  [24]float64 // A is the main series (solid, with a soft fill); B a second one (dotted), may be all NaN
	Unit  string      // above the y axis, e.g. "Mbps"
	Label string      // what the chart shows (aria-label)
	Empty string      // text when there is no reading at all
}

// DayChart is a 24-hour line chart: x is the clock of today in EAT (00:00 to 24:00, each hour's
// value at the middle of its hour), y runs from zero to a round value above the peak in three or
// four steps. The plot stretches to its box; the tick labels are HTML beside and under it, spaced
// with the gridlines.
func DayChart(o DayOpts) template.HTML {
	peak, have := 0.0, false
	for _, s := range [][24]float64{o.A, o.B} {
		for _, v := range s {
			if finite(v) {
				have = true
				peak = math.Max(peak, v)
			}
		}
	}
	if !have {
		if o.Empty == "" {
			o.Empty = "No readings today yet"
		}
		return template.HTML(`<p class="muted nil">` + esc(o.Empty) + `</p>`)
	}
	step, top := speedAxis(peak, peak, SpeedTicks+1)
	if top <= 0 || step <= 0 {
		step, top = 1, 4
	}
	nt := int(math.Round(top / step))
	const W, H = 240.0, 100.0
	x := func(i int) float64 { return W * (float64(i) + .5) / 24 }
	y := func(v float64) float64 { return H - H*math.Max(v, 0)/top }
	var b strings.Builder
	b.WriteString(`<div class="dchart">`)
	if o.Unit != "" {
		fmt.Fprintf(&b, `<span class="du">%s</span>`, esc(o.Unit))
	}
	b.WriteString(`<div class="dy" aria-hidden="true">`)
	for k := nt; k >= 0; k-- {
		fmt.Fprintf(&b, `<span>%s</span>`, tickText(float64(k)*step, step))
	}
	b.WriteString(`</div>`)
	fmt.Fprintf(&b, `<svg class="dplot" viewBox="0 0 %.0f %.0f" preserveAspectRatio="none" role="img" aria-label="%s">`, W, H, esc(o.Label))
	for k := 0; k <= nt; k++ {
		fmt.Fprintf(&b, `<path class="g" d="M0 %.2fH%.0f" vector-effect="non-scaling-stroke"/>`, y(float64(k)*step), W)
	}
	draw := func(vals [24]float64, cls string, area bool) {
		for _, r := range runs(vals[:]) {
			pts := make([][2]float64, len(r))
			for j, i := range r {
				pts[j] = [2]float64{x(i), y(vals[i])}
			}
			if len(pts) == 1 {
				fmt.Fprintf(&b, `<path class="%s" d="M%.1f %.1fh.1" vector-effect="non-scaling-stroke"/>`, cls, pts[0][0], pts[0][1])
				continue
			}
			d := smooth(pts)
			if area {
				fmt.Fprintf(&b, `<path class="%s fill" d="%sL%.1f %.0fL%.1f %.0fZ"/>`, cls, d, pts[len(pts)-1][0], H, pts[0][0], H)
			}
			fmt.Fprintf(&b, `<path class="%s" d="%s" vector-effect="non-scaling-stroke"/>`, cls, d)
		}
	}
	draw(o.A, "la", true)
	draw(o.B, "lb", false)
	b.WriteString(`</svg><div class="dx" aria-hidden="true"><span>00:00</span><span>06:00</span><span>12:00</span><span>18:00</span><span>24:00</span></div></div>`)
	return template.HTML(b.String())
}

// HourStrip is a row of 24 cells, one per EAT hour of today, for a percentage that is normally 100
// (routers up): a full cell when the hour was at least 99.5 %, a short warning cell when some of it
// was down, a short bad cell under 50 %, and an empty track for an hour with no reading. Each cell
// has its hour and value as a tooltip.
func HourStrip(vals [24]float64, label string) template.HTML {
	var b strings.Builder
	fmt.Fprintf(&b, `<div class="hstrip" role="img" aria-label="%s">`, esc(label))
	for i, v := range vals {
		cls, tip := "none", fmt.Sprintf("%02d:00: no reading", i)
		if finite(v) {
			tip = fmt.Sprintf("%02d:00: %s%% up", i, trimPct(v))
			switch {
			case v >= 99.5:
				cls = "up"
			case v >= 50:
				cls = "part"
			default:
				cls = "down"
			}
		}
		fmt.Fprintf(&b, `<i class="%s" title="%s"></i>`, cls, esc(tip))
	}
	b.WriteString(`</div>`)
	return template.HTML(b.String())
}

// trimPct writes a percentage with one decimal, without a trailing ".0".
func trimPct(v float64) string {
	s := fmt.Sprintf("%.1f", v)
	return strings.TrimSuffix(s, ".0")
}

// Ring is a progress ring for a share from 0 to 100 (clamped), drawn on a full-circle track.
func Ring(pct float64, size int, label string) template.HTML {
	if !finite(pct) {
		pct = 0
	}
	pct = math.Max(0, math.Min(100, pct))
	r := float64(size)/2 - 8
	c := 2 * math.Pi * r
	h := float64(size) / 2
	arc := ""
	if pct > 0 {
		arc = fmt.Sprintf(`<circle class="v" cx="%.1f" cy="%.1f" r="%.1f" stroke-dasharray="%.1f %.1f" transform="rotate(-90 %.1f %.1f)"/>`, h, h, r, c*pct/100, c, h, h)
	}
	return template.HTML(fmt.Sprintf(`<svg class="ring" viewBox="0 0 %d %d" width="%d" height="%d" role="img" aria-label="%s"><circle class="t" cx="%.1f" cy="%.1f" r="%.1f"/>%s</svg>`,
		size, size, size, size, esc(label), h, h, r, arc))
}

// SplitBar is one bar split into shares (biggest first as given), each part in its own tone
// (classes s1, s2, ... by position) with a small gap between parts. Parts of zero are left out.
func SplitBar(parts []float64, label string) template.HTML {
	var tot float64
	for _, p := range parts {
		if finite(p) && p > 0 {
			tot += p
		}
	}
	if tot <= 0 {
		return ""
	}
	const W, gap = 1000.0, 8.0
	var shown []int
	for i, p := range parts {
		if finite(p) && p > 0 {
			shown = append(shown, i)
		}
	}
	room := W - gap*float64(len(shown)-1)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="split" viewBox="0 0 %.0f 12" preserveAspectRatio="none" role="img" aria-label="%s">`, W, esc(label))
	x := 0.0
	for _, i := range shown {
		w := room * parts[i] / tot
		fmt.Fprintf(&b, `<rect class="s%d" x="%.1f" y="0" width="%.1f" height="12"/>`, i+1, x, w)
		x += w + gap
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

// HourMeans folds a series of bucket values with their EAT bucket times into 24 hourly means
// (NaN for an hour with no finite value). Buckets outside today's 24 hours are ignored.
func HourMeans(hours []int, vals []float64) [24]float64 {
	var sum [24]float64
	var n [24]int
	for i, h := range hours {
		if i >= len(vals) || h < 0 || h > 23 || !finite(vals[i]) {
			continue
		}
		sum[h] += vals[i]
		n[h]++
	}
	var out [24]float64
	for h := range out {
		if n[h] == 0 {
			out[h] = math.NaN()
			continue
		}
		out[h] = sum[h] / float64(n[h])
	}
	return out
}
