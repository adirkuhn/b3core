package recording

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
)

// ticksBinMagic starts a file of ticks kept read. A change of the format
// changes it, and the files of before are read past.
const ticksBinMagic = "WBTICKS1"

// The file of ticks kept read, beside the recording of a day: the magic, the
// size and the time of the recording it was read from, the count of ticks,
// then each tick as the change from the tick before, in varints.

// readTicksBin is the ticks kept read from a recording, when the file kept
// was read from the recording as it is now.
func readTicksBin(path string, source fs.FileInfo) ([]market.Tick, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	magic := make([]byte, len(ticksBinMagic))
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != ticksBinMagic {
		return nil, false
	}
	size, err1 := binary.ReadVarint(r)
	modified, err2 := binary.ReadVarint(r)
	count, err3 := binary.ReadUvarint(r)
	if errors.Join(err1, err2, err3) != nil || size != source.Size() || modified != source.ModTime().UnixNano() || count > 1<<28 {
		return nil, false
	}
	ticks := make([]market.Tick, count)
	var at, last, bid, ask int64
	for i := range ticks {
		values := [5]int64{}
		for j := range values {
			v, err := binary.ReadVarint(r)
			if err != nil {
				return nil, false
			}
			values[j] = v
		}
		at, last, bid, ask = at+values[0], last+values[1], bid+values[2], ask+values[3]
		ticks[i] = market.Tick{At: time.UnixMilli(at).UTC(), Last: market.Points(last), Bid: market.Points(bid), Ask: market.Points(ask), Volume: values[4]}
	}
	return ticks, true
}

// writeTicksBin keeps the ticks read from a recording beside it, by a file
// written apart and then renamed, so that a broken write leaves none.
func writeTicksBin(path string, source fs.FileInfo, ticks []market.Tick) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ticks-*.bin")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	w := bufio.NewWriterSize(tmp, 1<<20)
	buf := make([]byte, binary.MaxVarintLen64)
	put := func(v int64) { _, _ = w.Write(buf[:binary.PutVarint(buf, v)]) }
	_, _ = w.WriteString(ticksBinMagic)
	put(source.Size())
	put(source.ModTime().UnixNano())
	_, _ = w.Write(buf[:binary.PutUvarint(buf, uint64(len(ticks)))])
	var at, last, bid, ask int64
	for _, t := range ticks {
		ms := t.At.UnixMilli()
		put(ms - at)
		put(int64(t.Last) - last)
		put(int64(t.Bid) - bid)
		put(int64(t.Ask) - ask)
		put(t.Volume)
		at, last, bid, ask = ms, int64(t.Last), int64(t.Bid), int64(t.Ask)
	}
	if err := errors.Join(w.Flush(), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
