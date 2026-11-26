package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// streamPage lets the user open a torrent from an info hash or a magnet
// link and play it without waiting for a scrape.
func (a *app) streamPage(c *ui.Context, p palette) {
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(24, 26, 30, 26).Gap(16).MaxWidth(780).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, "Stream from a link").FontSize(21).Bold().TextColor(p.text)
				ui.Text(c, "Paste a magnet link or an info hash. Torre fetches its metadata and starts the video while it downloads.").
					FontSize(12).TextColor(p.muted).Wrap()
			})

			ui.Column(c).Padding(18, 20).Radius(16).Background(p.surface).Border(1, p.border).Gap(14).Children(func() {
				ui.Column(c).Gap(5).Children(func() {
					ui.Text(c, "Info hash").FontSize(11).TextColor(p.muted)
					ui.TextInput(c.Key("stream-hash"), &a.streamHash).Label("Info hash").Placeholder("40-character hex or 32-character base32")
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Grow(1).Height(1).Background(p.border)
					ui.Text(c, "OR A MAGNET LINK").FontSize(9.5).Bold().LetterSpacing(1.2).TextColor(p.faint)
					ui.Box(c).Grow(1).Height(1).Background(p.border)
				})
				ui.Column(c).Gap(5).Children(func() {
					ui.Text(c, "Magnet link").FontSize(11).TextColor(p.muted)
					ui.TextArea(c.Key("stream-magnet"), &a.streamMagnet).Height(94).Label("Magnet link").Placeholder("magnet:?xt=urn:btih:…")
				})
				if a.streamError != "" {
					ui.Text(c, a.streamError).FontSize(10.5).TextColor(p.danger).Wrap()
				}
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					if b := accentButton(c, p, "stream-start", "play", "Stream now"); b.Clicked() {
						a.streamManual(a.streamHash, a.streamMagnet)
					}
					if b := textButton(c, p, "stream-download", "download", "Add and download"); b.Clicked() {
						a.downloadManual(a.streamHash, a.streamMagnet)
					}
					ui.Spacer(c)
					if b := textButton(c, p, "stream-paste", "copy", "Paste from clipboard"); b.Clicked() {
						a.pasteManualLink(c.ReadClipboard())
					}
				})
			})

			ui.Column(c).Padding(16, 18).Radius(14).Background(p.surface2).Border(1, p.border).Gap(8).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icons["info"]).FontSize(14).TextColor(p.accent2)
					ui.Text(c, "How it works").FontSize(12.5).Bold().TextColor(p.text)
				})
				for _, line := range []string{
					"A magnet link takes precedence when both fields are filled.",
					"A bare info hash joins the swarm through DHT and its trackers.",
					"The torrent is added to your library so you can resume it later.",
					"Download keeps the whole release; streaming only keeps a window in RAM.",
				} {
					ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
						dot(c, p.accent, 5)
						ui.Text(c, line).FontSize(11).TextColor(p.muted).Grow(1).Wrap()
					})
				}
			})
		})
	})
}

// streamManual opens the torrent from either field in the player.
func (a *app) streamManual(hash, magnet string) {
	t, err := a.manualTorrent(hash, magnet)
	if err != nil {
		a.streamError = err.Error()
		return
	}
	a.streamHash, a.streamMagnet, a.streamError = "", "", ""
	a.playRelease(t)
}

// downloadManual adds the torrent from either field and downloads it.
func (a *app) downloadManual(hash, magnet string) {
	t, err := a.manualTorrent(hash, magnet)
	if err != nil {
		a.streamError = err.Error()
		return
	}
	a.streamHash, a.streamMagnet, a.streamError = "", "", ""
	a.downloadTorrent(t)
}

// pasteManualLink fills the field the clipboard's link belongs to.
func (a *app) pasteManualLink(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		a.streamError = "The clipboard is empty."
		return
	}
	a.streamError = ""
	if strings.HasPrefix(strings.ToLower(text), "magnet:") {
		a.streamMagnet = text
		return
	}
	a.streamHash = text
}
