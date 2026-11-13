package torrents

import (
	"context"
	"testing"

	"github.com/anacrolix/torrent/metainfo"
)

func TestMemoryStorageEvicts(t *testing.T) {
	const pieceLen = 1 << 20
	const pieces = 40
	info := &metainfo.Info{Name: "test.bin", PieceLength: pieceLen, Length: pieceLen * pieces, Pieces: make([]byte, 20*pieces)}
	ms := newMemoryStorage(32 << 20)
	ti, err := ms.OpenTorrent(context.Background(), info, metainfo.Hash{})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < pieces; i++ {
		p := ti.Piece(info.Piece(i))
		data := make([]byte, pieceLen)
		data[0] = byte(i)
		if _, err := p.WriteAt(data, 0); err != nil {
			t.Fatal(err)
		}
		if err := p.MarkComplete(); err != nil {
			t.Fatal(err)
		}
	}
	if got := ms.Bytes(); got > 32<<20 {
		t.Fatalf("cache bytes = %d, want <= 32 MiB", got)
	}
	first := ti.Piece(info.Piece(0))
	if c := first.Completion(); c.Complete {
		t.Fatal("oldest piece should have been evicted")
	}
	last := ti.Piece(info.Piece(pieces - 1))
	if c := last.Completion(); !c.Complete {
		t.Fatal("newest piece should be cached")
	}
	if _, err := last.ReadAt(make([]byte, 16), 0); err != nil {
		t.Fatal(err)
	}
	ms.Clear()
	if ms.Bytes() != 0 {
		t.Fatalf("cache bytes after Clear = %d", ms.Bytes())
	}
}
