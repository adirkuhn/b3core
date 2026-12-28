//go:build windows

package main

import (
	"errors"
	"fmt"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	ole "github.com/go-ole/go-ole"
)

// The RTD server of Profit, as Excel reaches it. Profit serves it from
// profitchart.exe, out of process, so this process may be 64-bit. Every call
// must come from the thread that opened the feed.

const progID = "RTDTrading.RtdServer"

// Slots of IRtdServer after IDispatch.
const (
	slotServerStart     = 7
	slotConnectData     = 8
	slotRefreshData     = 9
	slotDisconnectData  = 10
	slotHeartbeat       = 11
	slotServerTerminate = 12
)

const (
	sOK          = 0
	eNoInterface = 0x80004002
	eNotImpl     = 0x80004001
	// heartbeatEvery is how often the feed asks Profit whether it is alive.
	heartbeatEvery = 30 * time.Second
	// refreshEvery is how often the feed reads the news even without notice.
	refreshNews = 2 * time.Second
)

var (
	oleaut           = syscall.NewLazyDLL("oleaut32.dll")
	saCreateVector   = oleaut.NewProc("SafeArrayCreateVector")
	saPutElement     = oleaut.NewProc("SafeArrayPutElement")
	saGetElement     = oleaut.NewProc("SafeArrayGetElement")
	saDestroy        = oleaut.NewProc("SafeArrayDestroy")
	user32           = syscall.NewLazyDLL("user32.dll")
	peekMessage      = user32.NewProc("PeekMessageW")
	translateMessage = user32.NewProc("TranslateMessage")
	dispatchMessage  = user32.NewProc("DispatchMessageW")

	iidRtdServer   = ole.NewGUID("{EC0E6191-DB51-11D3-8F3E-00C04F3651B8}")
	iidUpdateEvent = ole.NewGUID("{A43788C1-D91B-11D3-8F39-00C04F3651B8}")
)

// callback is the IRTDUpdateEvent that Profit calls. There is one per
// process; its vtable must outlive every feed.
type callback struct {
	vtbl *[11]uintptr
	refs int32
}

var (
	notified     atomic.Bool
	disconnected atomic.Bool
	heartbeatMS  atomic.Int32
	cbVtbl       [11]uintptr
	cb           callback
)

func init() {
	heartbeatMS.Store(15000)
	cbVtbl = [11]uintptr{
		syscall.NewCallback(func(this uintptr, g *ole.GUID, ppv *uintptr) uintptr { // QueryInterface
			if ole.IsEqualGUID(g, ole.IID_IUnknown) || ole.IsEqualGUID(g, ole.IID_IDispatch) || ole.IsEqualGUID(g, iidUpdateEvent) {
				*ppv = this
				atomic.AddInt32(&cb.refs, 1)
				return sOK
			}
			*ppv = 0
			return eNoInterface
		}),
		syscall.NewCallback(func(this uintptr) uintptr { return uintptr(atomic.AddInt32(&cb.refs, 1)) }),
		syscall.NewCallback(func(this uintptr) uintptr { return uintptr(atomic.AddInt32(&cb.refs, -1)) }),
		syscall.NewCallback(func(this uintptr, n *uint32) uintptr { *n = 0; return sOK }),  // GetTypeInfoCount
		syscall.NewCallback(func(this, a, b, c uintptr) uintptr { return eNotImpl }),       // GetTypeInfo
		syscall.NewCallback(func(this, a, b, c, d, e uintptr) uintptr { return eNotImpl }), // GetIDsOfNames
		syscall.NewCallback(func(this, id, a, b, c, d, e, f, g uintptr) uintptr { // Invoke
			switch id {
			case 10:
				notified.Store(true)
			case 12:
				disconnected.Store(true)
			}
			return sOK
		}),
		syscall.NewCallback(func(this uintptr) uintptr { notified.Store(true); return sOK }), // UpdateNotify
		syscall.NewCallback(func(this uintptr, p *int32) uintptr { *p = heartbeatMS.Load(); return sOK }),
		syscall.NewCallback(func(this, v uintptr) uintptr { heartbeatMS.Store(int32(v)); return sOK }),
		syscall.NewCallback(func(this uintptr) uintptr { disconnected.Store(true); return sOK }), // Disconnect
	}
	cb.vtbl, cb.refs = &cbVtbl, 1
}

type topic struct{ ticker, field string }

// rtdFeed implements Feed on the RTD server of Profit.
type rtdFeed struct {
	server   *ole.IUnknown
	next     int32
	topics   map[int32]topic
	ids      map[string][]int32
	first    []Update
	refresh  time.Time
	alive    time.Time
	finished bool
}

// openFeed starts the RTD server of Profit. Profit must be open and logged in.
func openFeed() (*rtdFeed, error) {
	runtime.LockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		var oleErr *ole.OleError
		// S_FALSE: already initialised on this thread.
		if !errors.As(err, &oleErr) || oleErr.Code() != 1 {
			return nil, fmt.Errorf("start COM: %w", err)
		}
	}
	clsid, err := ole.CLSIDFromProgID(progID)
	if err != nil {
		return nil, errors.New("Profit is not installed: its RTD server is not registered")
	}
	server, err := ole.CreateInstance(clsid, iidRtdServer)
	if err != nil {
		return nil, fmt.Errorf("reach the RTD server of Profit (is Profit open?): %w", err)
	}
	disconnected.Store(false)
	var started int32
	if hr := call(server, slotServerStart, uintptr(unsafe.Pointer(&cb)), uintptr(unsafe.Pointer(&started))); hr != sOK || started != 1 {
		server.Release()
		return nil, fmt.Errorf("start the RTD server of Profit: %#x", hr)
	}
	now := time.Now()
	return &rtdFeed{server: server, topics: map[int32]topic{}, ids: map[string][]int32{}, refresh: now, alive: now}, nil
}

func call(obj *ole.IUnknown, slot int, args ...uintptr) uintptr {
	vtbl := *(**[16]uintptr)(unsafe.Pointer(obj))
	r, _, _ := syscall.SyscallN(vtbl[slot], append([]uintptr{uintptr(unsafe.Pointer(obj))}, args...)...)
	return r
}

// Subscribe implements Feed.
func (f *rtdFeed) Subscribe(ticker string) error {
	for _, field := range Fields {
		f.next++
		id := f.next
		sa, err := strings2(ticker+"_B_0", field)
		if err != nil {
			return err
		}
		getNew := int16(-1)
		var out ole.VARIANT
		hr := call(f.server, slotConnectData, uintptr(id), uintptr(unsafe.Pointer(&sa)), uintptr(unsafe.Pointer(&getNew)), uintptr(unsafe.Pointer(&out)))
		saDestroy.Call(sa)
		if hr != sOK {
			return fmt.Errorf("follow %s %s: %#x", ticker, field, hr)
		}
		f.topics[id] = topic{ticker, field}
		f.ids[ticker] = append(f.ids[ticker], id)
		f.first = append(f.first, Update{Ticker: ticker, Field: field, Value: valueOf(&out)})
		_ = ole.VariantClear(&out)
	}
	return nil
}

// Unsubscribe implements Feed.
func (f *rtdFeed) Unsubscribe(ticker string) error {
	for _, id := range f.ids[ticker] {
		call(f.server, slotDisconnectData, uintptr(id))
		delete(f.topics, id)
	}
	delete(f.ids, ticker)
	return nil
}

// Poll implements Feed.
func (f *rtdFeed) Poll(wait time.Duration) ([]Update, error) {
	out := f.first
	f.first = nil
	until := time.Now().Add(wait)
	for {
		pump()
		if disconnected.Load() {
			return out, ErrClosed
		}
		now := time.Now()
		if now.Sub(f.alive) >= heartbeatEvery {
			var alive int32
			if hr := call(f.server, slotHeartbeat, uintptr(unsafe.Pointer(&alive))); hr != sOK || alive != 1 {
				return out, ErrClosed
			}
			f.alive = now
		}
		if notified.Swap(false) || now.Sub(f.refresh) >= refreshNews {
			f.refresh = now
			news, err := f.news()
			if err != nil {
				return out, err
			}
			out = append(out, news...)
		}
		if len(out) > 0 || !now.Before(until) {
			return out, nil
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (f *rtdFeed) news() ([]Update, error) {
	var count int32
	var arr uintptr
	if hr := call(f.server, slotRefreshData, uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&arr))); hr != sOK {
		return nil, fmt.Errorf("read the news of Profit: %#x: %w", hr, ErrClosed)
	}
	if arr == 0 {
		return nil, nil
	}
	defer saDestroy.Call(arr)
	var out []Update
	// A two-dimensional array: the topic in row 0 and its value in row 1.
	for j := int32(0); j < count; j++ {
		var id, value ole.VARIANT
		index := [2]int32{0, j}
		saGetElement.Call(arr, uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&id)))
		index = [2]int32{1, j}
		saGetElement.Call(arr, uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&value)))
		if n, ok := valueOf(&id).(int32); ok {
			if t, ok := f.topics[n]; ok {
				out = append(out, Update{Ticker: t.ticker, Field: t.field, Value: valueOf(&value)})
			}
		}
		_ = ole.VariantClear(&id)
		_ = ole.VariantClear(&value)
	}
	return out, nil
}

// Close implements Feed.
func (f *rtdFeed) Close() {
	if f.finished {
		return
	}
	f.finished = true
	for id := range f.topics {
		call(f.server, slotDisconnectData, uintptr(id))
	}
	call(f.server, slotServerTerminate)
	f.server.Release()
	ole.CoUninitialize()
}

// strings2 is the SAFEARRAY of two texts that names a topic.
func strings2(a, b string) (uintptr, error) {
	sa, _, _ := saCreateVector.Call(uintptr(ole.VT_VARIANT), 0, 2)
	if sa == 0 {
		return 0, errors.New("no memory for a topic")
	}
	for i, s := range []string{a, b} {
		v := ole.NewVariant(ole.VT_BSTR, int64(uintptr(unsafe.Pointer(ole.SysAllocString(s)))))
		index := int32(i)
		saPutElement.Call(sa, uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&v)))
		_ = ole.VariantClear(&v)
	}
	return sa, nil
}

// valueOf keeps only the kinds the book reads: numbers and texts.
func valueOf(v *ole.VARIANT) (out any) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()
	switch x := v.Value().(type) {
	case float64, float32, int32, int64, string:
		return x
	case int16:
		return int32(x)
	case int8:
		return int32(x)
	}
	return nil
}

func pump() {
	var msg [48]byte
	for {
		r, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1)
		if r == 0 {
			return
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}
