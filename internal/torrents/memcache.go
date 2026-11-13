package torrents

import (
	"container/list"
	"context"
	"errors"
	"io"
	"sync"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
)

// memoryStorage keeps the pieces a stream needs in a bounded LRU window in
// RAM. Pieces behind the play position are evicted as new ones arrive, and
// the client is told they are missing so a seek back re-downloads them.
//
// It is a storage.ClientImpl for one torrent; the engine creates one per
// streaming session.
type memoryStorage struct {
	cap int64

	mu      sync.Mutex
	pieces  []*memoryPiece
	lru     *list.List
	bytes   int64
	info    *metainfo.Info
	torrent *torrent.Torrent
	closed  bool
}

type memoryPiece struct {
	store  *memoryStorage
	index  int
	length int64

	// data, complete and accounted are protected by store.mu.
	data      []byte
	complete  bool
	accounted bool
	used      *list.Element
}

var (
	_ storage.ClientImplCloser = (*memoryStorage)(nil)
	_ storage.PieceImpl        = (*memoryPiece)(nil)
)

func newMemoryStorage(capBytes int64) *memoryStorage {
	if capBytes <= 0 {
		capBytes = 512 << 20
	}
	// Keep at least a few pieces so a small setting does not thrash.
	if capBytes < 32<<20 {
		capBytes = 32 << 20
	}
	return &memoryStorage{cap: capBytes, lru: list.New()}
}

// OpenTorrent prepares the memory store for the torrent's info.
func (m *memoryStorage) OpenTorrent(_ context.Context, info *metainfo.Info, _ metainfo.Hash) (storage.TorrentImpl, error) {
	if info == nil {
		return storage.TorrentImpl{}, errors.New("memory storage needs torrent info")
	}
	m.mu.Lock()
	m.info = info
	m.pieces = make([]*memoryPiece, info.NumPieces())
	m.bytes = 0
	m.lru.Init()
	m.closed = false
	m.mu.Unlock()
	return storage.TorrentImpl{
		Piece: func(p metainfo.Piece) storage.PieceImpl {
			return m.piece(p.Index(), p.Length())
		},
		Close: m.Close,
	}, nil
}

func (m *memoryStorage) piece(index int, length int64) *memoryPiece {
	m.mu.Lock()
	defer m.mu.Unlock()
	if index < 0 || index >= len(m.pieces) {
		return &memoryPiece{store: m, index: index, length: length}
	}
	p := m.pieces[index]
	if p == nil {
		p = &memoryPiece{store: m, index: index, length: length}
		m.pieces[index] = p
	}
	return p
}

// setTorrent lets evictions update the client's completion state.
func (m *memoryStorage) setTorrent(t *torrent.Torrent) {
	m.mu.Lock()
	m.torrent = t
	m.mu.Unlock()
}

// Bytes is how much piece data is in RAM now.
func (m *memoryStorage) Bytes() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bytes
}

// Clear drops every cached piece and tells the client they are missing.
func (m *memoryStorage) Clear() {
	m.mu.Lock()
	evicted := make([]int, 0, len(m.pieces))
	for i, p := range m.pieces {
		if p != nil && p.data != nil {
			p.data = nil
			p.complete = false
			p.accounted = false
			if p.used != nil {
				m.lru.Remove(p.used)
				p.used = nil
			}
			evicted = append(evicted, i)
		}
	}
	m.bytes = 0
	t := m.torrent
	m.mu.Unlock()
	m.notifyMissing(t, evicted)
}

func (m *memoryStorage) Close() error {
	m.mu.Lock()
	m.closed = true
	for _, p := range m.pieces {
		if p != nil {
			p.data = nil
			p.complete = false
			p.accounted = false
			p.used = nil
		}
	}
	m.pieces = nil
	m.lru.Init()
	m.bytes = 0
	m.torrent = nil
	m.mu.Unlock()
	return nil
}

func (p *memoryPiece) ReadAt(b []byte, off int64) (int, error) {
	m := p.store
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || p.data == nil {
		return 0, io.EOF
	}
	if off < 0 || off >= int64(len(p.data)) {
		return 0, io.EOF
	}
	n := copy(b, p.data[off:])
	if p.used != nil {
		m.lru.MoveToBack(p.used)
	}
	if n < len(b) {
		return n, io.EOF
	}
	return n, nil
}

func (p *memoryPiece) WriteAt(b []byte, off int64) (int, error) {
	m := p.store
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return 0, errors.New("stream cache is closed")
	}
	if off < 0 || off+int64(len(b)) > p.length {
		m.mu.Unlock()
		return 0, errors.New("write outside piece")
	}
	if p.data == nil {
		p.data = make([]byte, p.length)
	}
	n := copy(p.data[off:], b)
	m.mu.Unlock()
	return n, nil
}

func (p *memoryPiece) MarkComplete() error {
	m := p.store
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return errors.New("stream cache is closed")
	}
	if p.data == nil {
		p.data = make([]byte, p.length)
	}
	p.complete = true
	if !p.accounted {
		m.bytes += int64(len(p.data))
		p.accounted = true
	}
	if p.used == nil {
		p.used = m.lru.PushBack(p.index)
	} else {
		m.lru.MoveToBack(p.used)
	}
	evicted := m.evictLocked()
	t := m.torrent
	m.mu.Unlock()
	m.notifyMissing(t, evicted)
	return nil
}

func (p *memoryPiece) MarkNotComplete() error {
	m := p.store
	m.mu.Lock()
	if p.accounted {
		m.bytes -= int64(len(p.data))
		p.accounted = false
	}
	p.data = nil
	p.complete = false
	if p.used != nil {
		m.lru.Remove(p.used)
		p.used = nil
	}
	m.mu.Unlock()
	return nil
}

func (p *memoryPiece) Completion() storage.Completion {
	m := p.store
	m.mu.Lock()
	defer m.mu.Unlock()
	return storage.Completion{Ok: true, Complete: p.complete && p.data != nil}
}

// evictLocked removes least-recently-used pieces until the cache fits. It
// never evicts the last piece, so one oversized piece can still be read.
func (m *memoryStorage) evictLocked() []int {
	var evicted []int
	for m.bytes > m.cap && m.lru.Len() > 1 {
		front := m.lru.Front()
		if front == nil {
			break
		}
		index, _ := front.Value.(int)
		p := m.pieces[index]
		m.lru.Remove(front)
		if p == nil {
			continue
		}
		p.used = nil
		if p.data != nil {
			if p.accounted {
				m.bytes -= int64(len(p.data))
				p.accounted = false
			}
			p.data = nil
			p.complete = false
			evicted = append(evicted, index)
		}
	}
	return evicted
}

// notifyMissing updates the client outside the storage lock. A closed or
// dropped torrent makes the update meaningless, and a recover protects the
// process from a torrent that closed between the check and the call.
func (m *memoryStorage) notifyMissing(t *torrent.Torrent, indices []int) {
	if t == nil || len(indices) == 0 {
		return
	}
	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed {
		return
	}
	go func() {
		defer func() { _ = recover() }()
		for _, index := range indices {
			t.Piece(index).UpdateCompletion()
		}
	}()
}

// unusedStorage is the client's default storage. Every Torre torrent gets
// its own storage (RAM for streaming, files for downloads), so the default
// is never legitimately used. Keeping it empty avoids the piece-completion
// database the file backend would create in the data directory.
type unusedStorage struct{}

func (unusedStorage) OpenTorrent(context.Context, *metainfo.Info, metainfo.Hash) (storage.TorrentImpl, error) {
	return storage.TorrentImpl{}, errors.New("torrent has no storage assigned")
}
