package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// streamPage lets the user open a torrent from an info hash or a magnet
// link and play it without waiting for a scrape.
func (a *app) streamPage(p palette) {
	c := ui.Current()
	ui.ScrollView().Style(s.Grow(1)).Children(func() {
		ui.Column().Style(s.Padding(24, 26, 30, 26), s.Gap(16), s.MaxWidth(780)).Children(func() {
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Text("Stream from a link").Style(s.FontSize(21), s.FontWeight(s.Bold), s.TextColor(p.text))
				ui.Text("Paste a magnet link or an info hash. Torre fetches its metadata and starts the video while it downloads.").
					Style(s.FontSize(12), s.TextColor(p.muted))
			})

			ui.Column().Style(s.Padding(18, 20), s.Radius(16), s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(14)).Children(func() {
				ui.Column().Style(s.Gap(5)).Children(func() {
					ui.Text("Info hash").Style(s.FontSize(11), s.TextColor(p.muted))
					hashSig := ui.NewSignal(a.streamHash)
					ui.TextInput(hashSig).OnChange(func() { a.streamHash = hashSig.Peek() }).Placeholder("40-character hex or 32-character base32").Key("stream-hash").Label("Info hash")
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Grow(1), s.Height(1), s.Background(p.border))
					ui.Text("OR A MAGNET LINK").Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.LetterSpacing(1.2), s.TextColor(p.faint))
					ui.Box().Style(s.Grow(1), s.Height(1), s.Background(p.border))
				})
				ui.Column().Style(s.Gap(5)).Children(func() {
					ui.Text("Magnet link").Style(s.FontSize(11), s.TextColor(p.muted))
					magnetSig := ui.NewSignal(a.streamMagnet)
					ui.TextArea(magnetSig).OnChange(func() { a.streamMagnet = magnetSig.Peek() }).Placeholder("magnet:?xt=urn:btih:…").Key("stream-magnet").Style(s.Height(94)).Label("Magnet link")
				})
				if a.streamError != "" {
					ui.Text(a.streamError).Style(s.FontSize(10.5), s.TextColor(p.danger))
				}
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					var b ui.Element
					b = accentButton(p, "stream-start", "play", "Stream now")
					b.OnClick(func() {
						defer a.touch()
						a.streamManual(a.streamHash, a.streamMagnet)
					})
					b = textButton(p, "stream-download", "download", "Add and download")
					b.OnClick(func() {
						defer a.touch()
						a.downloadManual(a.streamHash, a.streamMagnet)
					})
					ui.Spacer()
					b = textButton(p, "stream-paste", "copy", "Paste from clipboard")
					b.OnClick(func() {
						defer a.touch()
						a.pasteManualLink(c.Clipboard().Text())
					})
				})
			})

			ui.Column().Style(s.Padding(16, 18), s.Radius(14), s.Background(p.surface2), s.BorderWidth(1), s.BorderColor(p.border), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Icon(icons["info"]).Style(s.FontSize(14), s.TextColor(p.accent2))
					ui.Text("How it works").Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(p.text))
				})
				for _, line := range []string{
					"A magnet link takes precedence when both fields are filled.",
					"A bare info hash joins the swarm through DHT and its trackers.",
					"The torrent is added to your library so you can resume it later.",
					"Download keeps the whole release; streaming only keeps a window in RAM.",
				} {
					ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
						dot(p.accent, 5)
						ui.Text(line).Style(s.FontSize(11), s.TextColor(p.muted), s.Grow(1))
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
