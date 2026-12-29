package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/plugins"
	"github.com/fzn0x/mixmusic/locales"
)

// Render and copy the same snapshot. Refreshing is local: it never calls
// a provider, checks credentials or retries a failed write.
func (s *shell) pluginDiagnostics(open *ui.Signal[bool], p addons.Plugin) {
	read := func() *plugins.Diagnostics { d := s.plugins.Diagnostics(p.ID); return &d }
	snapshot := ui.NewSignal(read())
	s.dialog(open, dialogOptions{key: "plugin-diagnostics", title: locales.PluginDiagnosticsTitle(p.Name), width: 560}, func() {
		ui.DynamicOn(snapshot.Get, func(d *plugins.Diagnostics) {
			s.infoRows(pluginDiagnosticRows(p, *d))
		})
	}, func() {
		ui.Show(func() bool { return snapshot.Get().State == "failed" }, func() {
			s.dialogButton("plugin-retry", locales.DownloadsRetry(), false).OnClick(func() {
				if s.plugins.RetryFailed(p.ID, p.Version) {
					s.syncPlugins()
				}
				open.Set(false)
			})
		})
		s.dialogButton("plugin-refresh", locales.LyricsChoiceRefresh(), false).OnClick(func() { snapshot.Set(read()) })
		s.dialogButton("plugin-copy", locales.AccountSettingsCopy(), false).OnClick(func() {
			var out strings.Builder
			for _, r := range pluginDiagnosticRows(p, *snapshot.Peek()) {
				fmt.Fprintf(&out, "%s: %s\n", r.label, r.value)
			}
			copyText(out.String())
			s.pushNote(notice(locales.PluginDiagnosticsCopied()))
		})
		s.dialogButton("plugin-close", locales.TrackInfoClose(), true).AutoFocus().OnClick(func() { open.Set(false) })
	})
}

func pluginDiagnosticRows(p addons.Plugin, d plugins.Diagnostics) []infoRow {
	rows := []infoRow{
		{"ID", p.ID, false},
		{locales.AboutVersion(), p.Version, false},
		{locales.PluginDiagnosticsStatus(), locales.PluginDiagnosticsState(d.State), d.State == "failed"},
	}
	if d.State != "running" && d.State != "starting" {
		return rows
	}
	rows = append(rows, infoRow{locales.PluginDiagnosticsUptime(), d.Uptime.Truncate(time.Second).String(), false}, infoRow{locales.PluginDiagnosticsQueue(), count(d.Queued), false})
	for _, source := range d.Sources {
		rows = append(rows, infoRow{locales.PluginDiagnosticsSource(source.ID), strings.Join(source.Operations, ", "), false})
	}
	for _, r := range d.Capabilities {
		average := "—"
		if r.Calls > 0 {
			average = (r.Total / time.Duration(r.Calls)).Round(time.Millisecond).String()
		}
		text := locales.PluginDiagnosticsCounts(count(r.Calls), count(r.Failures), count(r.Pending), average)
		if r.LastCode != "" {
			text += "\n" + locales.PluginDiagnosticsReason(r.LastCode) + " (" + r.LastCode + ")"
		}
		rows = append(rows, infoRow{r.Name, text, r.LastCode != ""})
	}
	return rows
}
