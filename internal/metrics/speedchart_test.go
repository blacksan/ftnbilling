package metrics

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Speed charts: time across (24-hour HH:mm in EAT), Mbps up the side from 0 to a round maximum
// with 3 to 4 labelled gridlines above zero, download a solid teal line over a soft fill, upload
// a dotted gold line without fill, and a Download / Upload legend with matching samples.
func TestSpeedLineChartAxesStyleAndLegend(t *testing.T) {
	from := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC) // 13:00 EAT
	var ts []time.Time
	var dn, up []float64
	for i := 0; i <= 12; i++ { // to 22:00 UTC = 01:00 EAT, so the labels cross midnight and the afternoon
		ts = append(ts, from.Add(time.Duration(i)*time.Hour))
		dn = append(dn, 40+float64(i)*3.7)
		up = append(up, 9+float64(i))
	}
	h := string(LineChart(LineOpts{T: ts, XLayout: "15:04", Unit: "Mbps", Series: SpeedSeries(dn, up), Ticks: SpeedTicks}))
	for _, want := range []string{">Mbps<", ">13:00<", ">01:00<", ">0<", `class="sst"`, `class="ssg"`, `class="fst"`, `stroke-dasharray="0.1 5"`, ">Download</li>", ">Upload</li>"} {
		if !strings.Contains(h, want) {
			t.Errorf("speed chart lacks %q", want)
		}
	}
	for _, bad := range []string{"AM", "PM", ">1:00<"} {
		if strings.Contains(h, bad) {
			t.Errorf("speed chart has %q: times are 24-hour HH:mm", bad)
		}
	}
	// the download has a soft fill (and an area sample in the legend); the upload has none
	if strings.Contains(h, `class="fsg"`) {
		t.Error("upload has a fill")
	}
	if !strings.Contains(h, `class="fst" fill="#1b8380" fill-opacity="0.15"`) {
		t.Error("download has no soft fill")
	}
	// y axis: 0 to a round maximum at or above the peak, 3 or 4 steps
	labels := regexp.MustCompile(`text-anchor="end" font-size="11.5" class="cm" fill="[^"]+">([0-9.]+)<`).FindAllStringSubmatch(h, -1)
	if n := len(labels) - 1; n < 3 || n > 4 {
		t.Fatalf("want 3 or 4 gridlines above zero, got %d: %v", n, labels)
	}
	peak := dn[len(dn)-1]
	top := labels[len(labels)-1][1]
	if v, err := strconv.ParseFloat(top, 64); err != nil || v < peak || v > peak*1.6 {
		t.Errorf("y axis tops out at %s for a peak of %.1f", top, peak)
	}
}

func TestSpeedTimeChartStyle(t *testing.T) {
	from := time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC) // 23:00 EAT
	ts := []time.Time{from, from.Add(30 * time.Minute), from.Add(time.Hour), from.Add(90 * time.Minute)}
	h := string(TimeChart(TimeChartOpts{From: from, To: from.Add(2 * time.Hour), T: ts, Unit: "Mbps", ZeroBase: true, XLayout: "15:04", Ticks: SpeedTicks,
		Series: SpeedLines([]float64{12, 30, 18, 25}, []float64{2, 4, 3, 5})}))
	for _, want := range []string{">Mbps<", ">23:00<", ">00:00<", ">01:00<", `class="sst"`, `class="ssg"`, `stroke-dasharray="0.1 5"`, ">Download</li>", ">Upload</li>"} {
		if !strings.Contains(h, want) {
			t.Errorf("speed time chart lacks %q", want)
		}
	}
	if strings.Contains(h, `class="fsg"`) {
		t.Error("upload has a fill")
	}
}

// Every time label on the charts is 24-hour, in EAT, whatever the server's zone: hourly buckets too.
func TestChartTimeLayoutsAre24HourEAT(t *testing.T) {
	for _, tier := range []Tier{T5, TH} {
		lay := XLayout(tier, "")
		if !strings.Contains(lay, "15:04") {
			t.Errorf("tier %v layout %q is not HH:mm", tier, lay)
		}
		got := time.Date(2026, 12, 1, 15, 5, 0, 0, time.UTC).In(EAT).Format(lay)
		if !strings.Contains(got, "18:05") {
			t.Errorf("tier %v: 15:05 UTC shows as %q, want 18:05 EAT", tier, got)
		}
	}
}

func TestZeroAxisSteps(t *testing.T) {
	for _, top := range []float64{0.04, 0.9, 3, 7.2, 41, 88.6, 99.9, 100, 101, 487, 950, 1234, 9800} {
		step, max := zeroAxis(top, 4)
		k := max / step
		if max < top || k < 3-1e-9 || k > 4+1e-9 {
			t.Errorf("top %v: step %v max %v (%v steps)", top, step, max, k)
		}
	}
}

// Small speeds keep honest labels: every gridline label is distinct and reads back as its value.
func TestSpeedAxisLabelsAreExact(t *testing.T) {
	from := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	re := regexp.MustCompile(`<line x1="\d+" x2="\d+" y1="([0-9.]+)" y2="[0-9.]+" class="cg"[^>]*/><text[^>]*class="cm"[^>]*>([^<]+)<`)
	for _, peak := range []float64{0.004, 0.09, 0.9, 9.5, 940} {
		ts := []time.Time{from, from.Add(time.Hour), from.Add(2 * time.Hour)}
		dn := []float64{peak / 3, peak, peak / 2}
		up := []float64{peak / 10, peak / 8, peak / 9}
		for name, h := range map[string]string{
			"line": string(LineChart(LineOpts{T: ts, Unit: "Mbps", Series: SpeedSeries(dn, up), Ticks: SpeedTicks})),
			"time": string(TimeChart(TimeChartOpts{From: from, To: from.Add(2 * time.Hour), T: ts, Unit: "Mbps", ZeroBase: true, Ticks: SpeedTicks, Series: SpeedLines(dn, up)})),
		} {
			m := re.FindAllStringSubmatch(h, -1)
			if len(m) < 4 || len(m) > 5 {
				t.Errorf("%s %v: %d gridlines", name, peak, len(m))
				continue
			}
			seen := map[string]bool{}
			var vals []float64
			for _, x := range m {
				if seen[x[2]] {
					t.Errorf("%s %v: label %q repeats: %v", name, peak, x[2], m)
				}
				seen[x[2]] = true
				v, err := strconv.ParseFloat(x[2], 64)
				if err != nil {
					t.Fatalf("%s %v: label %q", name, peak, x[2])
				}
				vals = append(vals, v)
			}
			step := vals[1] - vals[0]
			for i, v := range vals {
				if want := float64(i) * step; math.Abs(v-want) > step*1e-6 {
					t.Errorf("%s %v: label %d is %v, gridline is at %v (%v)", name, peak, i, v, want, vals)
				}
			}
			if top := vals[len(vals)-1]; top < peak {
				t.Errorf("%s %v: axis tops at %v", name, peak, top)
			}
		}
	}
}

// The axis top is the round value just above the data: 940 -> 1000, 9.5 -> 10; a cap line at 100 over
// lower data tops out at 100, and the axis only grows past a peak that sits exactly on it.
func TestSpeedAxisNiceMaxima(t *testing.T) {
	for _, c := range []struct{ top, peak, want float64 }{{940, 940, 1000}, {9.5, 9.5, 10}, {100, 64, 100}, {100, 100, 150}, {40, 40, 60}} {
		if _, max := speedAxis(c.top, c.peak, SpeedTicks+1); max != c.want {
			t.Errorf("top %v peak %v: max %v, want %v", c.top, c.peak, max, c.want)
		}
	}
}

// Speed charts never break on odd data: nothing, all NaN, one sample, a gap.
func TestSpeedChartsOddData(t *testing.T) {
	from := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	nan := math.NaN()
	one := []time.Time{from}
	three := []time.Time{from, from.Add(time.Hour), from.Add(2 * time.Hour)}
	if h := string(LineChart(LineOpts{T: three, Unit: "Mbps", Series: SpeedSeries([]float64{nan, nan, nan}, []float64{nan, nan, nan}), Ticks: SpeedTicks, Empty: "none yet"})); !strings.Contains(h, "none yet") || strings.Contains(h, "<svg") {
		t.Errorf("all-NaN line chart: %s", h)
	}
	if h := string(TimeChart(TimeChartOpts{From: from, To: from.Add(time.Hour), Unit: "Mbps", ZeroBase: true, Ticks: SpeedTicks, Series: SpeedLines(nil, nil), Empty: "none yet"})); !strings.Contains(h, "none yet") {
		t.Errorf("empty time chart: %s", h)
	}
	h := string(LineChart(LineOpts{T: one, Unit: "Mbps", Series: SpeedSeries([]float64{12}, []float64{3}), Ticks: SpeedTicks}))
	if !strings.Contains(h, "<circle") || strings.Contains(h, `class="fst" fill="#1b8380" fill-opacity="0.15" stroke="none"`) {
		t.Errorf("single sample should be a dot without a fill: %s", h)
	}
	h = string(LineChart(LineOpts{T: three, Unit: "Mbps", Series: SpeedSeries([]float64{10, nan, 30}, []float64{1, 2, 3}), Ticks: SpeedTicks}))
	if strings.Count(h, `<circle`) != 2 {
		t.Errorf("a gap leaves two single-sample dots: %s", h)
	}
	ts := append(three, from.Add(3*time.Hour))
	h = string(LineChart(LineOpts{T: ts, Unit: "Mbps", Series: SpeedSeries([]float64{10, 20, nan, 30}, []float64{1, 2, 3, 4}), Ticks: SpeedTicks}))
	if n := strings.Count(h, `class="fst" fill="#1b8380" fill-opacity="0.15" stroke="none"`); n != 1 {
		t.Errorf("download fill per unbroken run of two or more samples: got %d", n)
	}
	if strings.Contains(h, `class="fsg" fill="#8a6300" fill-opacity="0.15"`) {
		t.Error("upload must not be filled")
	}
}
