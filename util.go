package main

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/torre/app/internal/stream"
)

// bytes formats a size as "1.4 GB".
func bytes(n int64) string {
	if n <= 0 {
		return "—"
	}
	const unit = 1000
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// dirSize sums the bytes of the regular files under dir, so a removal can
// say how much disk it freed.
func dirSize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

// age formats how long ago t was.
func age(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dw ago", int(d.Hours()/24/7))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%dmo ago", int(d.Hours()/24/30))
	default:
		return t.Format("2 Jan 2006")
	}
}

// clock formats a position as h:mm:ss or m:ss.
func clock(seconds float64) string {
	if seconds < 0 || seconds > 1e9 {
		return "0:00"
	}
	total := int(seconds + 0.5)
	h, m, s := total/3600, (total%3600)/60, total%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// duration formats a duration with its largest two units.
func duration(d time.Duration) string {
	if d <= 0 {
		return "—"
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm %ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd %dh", int(d.Hours()/24), int(d.Hours())%24)
}

// count formats a number with thin separators.
func count(n int) string {
	s := fmt.Sprint(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// percent formats a fraction as "42%".
func percent(v float64) string {
	if v <= 0 {
		return "0%"
	}
	if v >= 1 {
		return "100%"
	}
	return fmt.Sprintf("%.0f%%", v*100)
}

// truncate shortens text to n runes with an ellipsis.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:max(1, n-1)]) + "…"
}

// cleanTitle removes the release tags from what a row shows, keeping the
// full name for the detail panel.
func cleanTitle(name string) string {
	return strings.TrimSpace(name)
}

// pill is a small rounded label.
func pill(text string, fg, bg style.Color) ui.Element {
	return ui.Row().Style(style.Padding(3, 8), style.Radius(999), style.Background(bg), style.Align(style.Center)).Children(func() {
		ui.Text(text).Style(style.FontSize(10.5), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true))
	})
}

// dot is a small colored circle.
func dot(col style.Color, size float32) ui.Element {
	return ui.Box().Style(style.Width(size), style.Height(size)).Style(style.Radius(size/2), style.Background(col), style.NoShrink(true))
}

// healthColor is the color of a seeder count.
func healthColor(p palette, seeders int) style.Color {
	switch {
	case seeders >= 20:
		return p.success
	case seeders >= 5:
		return p.warning
	case seeders > 0:
		return p.muted
	default:
		return p.danger
	}
}

// playbackLabel names a playback mode for the interface.
func playbackLabel(m stream.Mode) string {
	switch m {
	case stream.Direct:
		return "Direct"
	case stream.Remux:
		return "Remux"
	case stream.Transcode:
		return "Transcode"
	default:
		return "Auto"
	}
}

func playbackOptions() []string {
	return []string{"Auto", "Direct", "Remux", "Transcode"}
}

func playbackModeFromLabel(s string) stream.Mode {
	switch s {
	case "Direct":
		return stream.Direct
	case "Remux":
		return stream.Remux
	case "Transcode":
		return stream.Transcode
	default:
		return stream.Auto
	}
}

// scrapeSchedules lists the repeat intervals the Scraping settings offer, in
// minutes. Zero turns scheduled scrapes off.
var scrapeSchedules = []struct {
	label   string
	minutes int
}{
	{"Off", 0},
	{"Every 30 minutes", 30},
	{"Every hour", 60},
	{"Every 3 hours", 180},
	{"Every 6 hours", 360},
	{"Every 12 hours", 720},
	{"Every day", 1440},
}

// scrapeScheduleLabel names a schedule interval for the settings select.
func scrapeScheduleLabel(minutes int) string {
	for _, s := range scrapeSchedules {
		if s.minutes == minutes {
			return s.label
		}
	}
	return scrapeSchedules[0].label
}

// scrapeScheduleMinutes reads the interval a settings label names.
func scrapeScheduleMinutes(label string) int {
	for _, s := range scrapeSchedules {
		if s.label == label {
			return s.minutes
		}
	}
	return 0
}

// scrapeScheduleLabels lists the select's options.
func scrapeScheduleLabels() []string {
	labels := make([]string, 0, len(scrapeSchedules))
	for _, s := range scrapeSchedules {
		labels = append(labels, s.label)
	}
	return labels
}

// plural picks a singular or plural noun.
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
