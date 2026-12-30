package torrents

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/merkle"
	"github.com/anacrolix/torrent/metainfo"
)

// testSpec builds a torrent spec directly from info bytes, so tests do not
// need a magnet or network access.
func testSpec(t *testing.T, info *metainfo.Info, layers map[string]string) *torrent.TorrentSpec {
	t.Helper()
	infoBytes, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	mi := &metainfo.MetaInfo{InfoBytes: infoBytes, PieceLayers: layers}
	spec, err := torrent.TorrentSpecFromMetaInfoErr(mi)
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

func addTestSpec(t *testing.T, e *Engine, spec *torrent.TorrentSpec, infoHash, name, mode string) *Session {
	t.Helper()
	s, err := e.addSpec(spec, infoHash, name, mode, e.Config())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func v1Info(name string, pieceLen int64, pieces int, files ...metainfo.FileInfo) *metainfo.Info {
	info := &metainfo.Info{
		Name:        name,
		PieceLength: pieceLen,
		Pieces:      make([]byte, 20*pieces),
	}
	if len(files) == 0 {
		info.Length = pieceLen * int64(pieces)
	} else {
		info.Files = files
	}
	return info
}

func TestPauseResumePreservesMode(t *testing.T) {
	for _, mode := range []string{"stream", "download"} {
		t.Run(mode, func(t *testing.T) {
			e := newTestEngine(t)
			info := v1Info("stream.bin", 16384, 1)
			spec := testSpec(t, info, nil)
			s := addTestSpec(t, e, spec, spec.InfoHash.HexString(), "Test", mode)
			if st := s.Status(); st.Mode != mode || st.Paused {
				t.Fatalf("mode %q: initial status mode=%q paused=%v", mode, st.Mode, st.Paused)
			}
			s.Pause()
			if st := s.Status(); !st.Paused || st.Mode != mode {
				t.Fatalf("mode %q: paused status mode=%q paused=%v", mode, st.Mode, st.Paused)
			}
			s.Resume()
			if st := s.Status(); st.Paused || st.Mode != mode {
				t.Fatalf("mode %q: resumed status mode=%q paused=%v", mode, st.Mode, st.Paused)
			}
		})
	}
}

// Choosing another file in a stream must give the new file a priority again;
// previously the chosen file stayed unselected if it had been deprioritized.
func TestChooseFileRestoresPriority(t *testing.T) {
	e := newTestEngine(t)
	info := v1Info("pack", 16384, 2,
		metainfo.FileInfo{Length: 16384, Path: []string{"a.mkv"}},
		metainfo.FileInfo{Length: 16384, Path: []string{"b.mkv"}},
	)
	spec := testSpec(t, info, nil)
	s := addTestSpec(t, e, spec, spec.InfoHash.HexString(), "Pack", "stream")
	if err := s.WaitInfo(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.ChooseFile(0); err != nil {
		t.Fatal(err)
	}
	files := s.torrent().Files()
	if files[0].Priority() != torrent.PiecePriorityNormal || files[1].Priority() != torrent.PiecePriorityNone {
		t.Fatalf("after choosing 0: priorities %v, %v", files[0].Priority(), files[1].Priority())
	}
	if err := s.ChooseFile(1); err != nil {
		t.Fatal(err)
	}
	files = s.torrent().Files()
	if files[1].Priority() != torrent.PiecePriorityNormal || files[0].Priority() != torrent.PiecePriorityNone {
		t.Fatalf("after choosing 1: priorities %v, %v", files[0].Priority(), files[1].Priority())
	}
}

func TestPromoteStreamToDownload(t *testing.T) {
	e := newTestEngine(t)
	info := v1Info("movie.bin", 16384, 2)
	spec := testSpec(t, info, nil)
	s := addTestSpec(t, e, spec, spec.InfoHash.HexString(), "Movie", "stream")
	ctx := context.Background()
	if err := s.WaitInfo(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureStorage(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.ChooseFile(0); err != nil {
		t.Fatal(err)
	}
	if !s.UsesMemory() {
		t.Fatal("stream should start in memory")
	}
	if err := s.PromoteToDownload(ctx); err != nil {
		t.Fatal(err)
	}
	if s.UsesMemory() {
		t.Fatal("session still uses memory after promotion")
	}
	if s.Dir == "" {
		t.Fatal("promotion left the download folder empty")
	}
	if _, err := os.Stat(s.Dir); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(); st.Paused || st.Mode != "download" {
		t.Fatalf("after promotion: mode=%q paused=%v", st.Mode, st.Paused)
	}
}

// A v2 torrent promoted after its RAM storage was opened must keep its piece
// layers; dropping them loses the v2 piece hashes.
func TestPromoteV2KeepsPieceLayers(t *testing.T) {
	e := newTestEngine(t)
	const pieceLen = int64(16384)
	pad := metainfo.HashForPiecePad(pieceLen)
	hashes := [][32]byte{
		sha256.Sum256([]byte("first piece")),
		sha256.Sum256([]byte("second piece")),
	}
	root := merkle.RootWithPadHash(hashes, pad)
	layer := string(hashes[0][:]) + string(hashes[1][:])
	info := &metainfo.Info{
		MetaVersion: 2,
		Name:        "v2test",
		PieceLength: pieceLen,
		FileTree: metainfo.FileTree{
			Dir: map[string]metainfo.FileTree{
				"video.bin": {File: metainfo.FileTreeFile{
					Length:     2 * pieceLen,
					PiecesRoot: string(root[:]),
				}},
			},
		},
	}
	layers := map[string]string{string(root[:]): layer}
	spec := testSpec(t, info, layers)
	s := addTestSpec(t, e, spec, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "v2test", "stream")
	ctx := context.Background()
	if err := s.WaitInfo(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureStorage(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.PromoteToDownload(ctx); err != nil {
		t.Fatal(err)
	}
	mi := s.torrent().Metainfo()
	if len(mi.PieceLayers) != 1 {
		t.Fatalf("piece layers after promotion = %d, want 1", len(mi.PieceLayers))
	}
	if got := mi.PieceLayers[string(root[:])]; got != layer {
		t.Fatal("piece layer changed during promotion")
	}
}

func TestValidPieceLayersDropsInvalidEntries(t *testing.T) {
	info := v1Info("v1.bin", 16384, 1)
	if got := validPieceLayers(info, map[string]string{"x": "y"}); got != nil {
		t.Fatalf("v1 torrent kept piece layers: %v", got)
	}
	const pieceLen = int64(16384)
	hashes := [][32]byte{sha256.Sum256([]byte("only piece"))}
	root := merkle.RootWithPadHash(hashes, metainfo.HashForPiecePad(pieceLen))
	info = &metainfo.Info{
		MetaVersion: 2,
		Name:        "v2",
		PieceLength: pieceLen,
		FileTree: metainfo.FileTree{
			Dir: map[string]metainfo.FileTree{
				"big.bin": {File: metainfo.FileTreeFile{
					Length:     2 * pieceLen,
					PiecesRoot: string(root[:]),
				}},
			},
		},
	}
	if got := validPieceLayers(info, map[string]string{string(root[:]): "short"}); got != nil {
		t.Fatalf("invalid layer kept: %v", got)
	}
}

// Toggling Seed at runtime has to affect completed downloads without a
// restart. The client always seeds internally; session policy gates it.
func TestSetSeedTogglesCompletedDownload(t *testing.T) {
	data := bytes.Repeat([]byte("a"), 16384)
	sum := sha1.Sum(data)
	info := &metainfo.Info{
		Name:        "seed.bin",
		PieceLength: 16384,
		Length:      int64(len(data)),
		Pieces:      sum[:],
	}
	e, err := New(context.Background(), Config{DownloadDir: t.TempDir(), Seed: false})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	spec := testSpec(t, info, nil)
	s := addTestSpec(t, e, spec, spec.InfoHash.HexString(), "Seed", "download")
	ctx := context.Background()
	if err := s.WaitInfo(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.PromoteToDownload(ctx); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "seed.bin"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.torrent().VerifyData(); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(); !st.Done {
		t.Fatalf("download not complete: completed=%d length=%d", st.Completed, st.Length)
	}
	if s.Status().Seeding {
		t.Fatal("seeding is on with Seed disabled")
	}
	e.SetSeed(true)
	if !s.Status().Seeding {
		t.Fatal("seeding did not turn on")
	}
	e.SetSeed(false)
	if s.Status().Seeding {
		t.Fatal("seeding did not turn off")
	}
}
