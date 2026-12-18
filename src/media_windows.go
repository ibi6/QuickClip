//go:build windows && (amd64 || arm64)

package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

type winGUID [16]byte
type comObject struct{ vt *[48]uintptr }

var (
	ole     = systemDLL("ole32.dll")
	mfplat  = systemDLL("mfplat.dll")
	mfwrite = systemDLL("mfreadwrite.dll")
)

func checkHR(name string, code uintptr) error {
	if int32(code) < 0 {
		return fmt.Errorf("%s (0x%08X)", name, uint32(code))
	}
	return nil
}
func apiHR(d *syscall.LazyDLL, name string, args ...any) error {
	p := d.NewProc(name)
	if err := p.Find(); err != nil {
		return fmt.Errorf("%s 不可用", name)
	}
	return checkHR(name, invoke(p, args...))
}

// Both supported architectures pass COM integer arguments in 64-bit slots.
// Keep Go out-parameters pinned until the foreign call returns.
func (o *comObject) method(slot int, args ...any) error {
	var a [10]uintptr
	a[0] = uintptr(unsafe.Pointer(o))
	var pins runtime.Pinner
	defer pins.Unpin()
	for i, v := range args {
		switch x := v.(type) {
		case unsafe.Pointer:
			if x != nil {
				pins.Pin(x)
			}
			a[i+1] = uintptr(x)
		case *comObject:
			a[i+1] = uintptr(unsafe.Pointer(x))
		case int:
			a[i+1] = uintptr(x)
		case int64:
			a[i+1] = uintptr(x)
		case uint32:
			a[i+1] = uintptr(x)
		case uintptr:
			a[i+1] = x
		default:
			panic("COM argument type")
		}
	}
	hr, _, _ := syscall.SyscallN(o.vt[slot], a[:len(args)+1]...)
	runtime.KeepAlive(args)
	if int32(hr) < 0 {
		return fmt.Errorf("COM 方法 %d (0x%08X)", slot, uint32(hr))
	}
	return nil
}
func (o *comObject) release() {
	if o != nil {
		syscall.SyscallN(o.vt[2], uintptr(unsafe.Pointer(o)))
	}
}
func (o *comObject) set(key *winGUID, v int) error { return o.method(21, ptr(key), v) }

type property struct {
	k *winGUID
	v int
}

func (o *comObject) fields(kv ...property) error {
	for _, p := range kv {
		if err := o.set(p.k, p.v); err != nil {
			return err
		}
	}
	return nil
}
func (o *comObject) ratio(key *winGUID, a, b int) error {
	return o.method(22, ptr(key), int64(a)<<32|int64(b))
}
func newType(major, format *winGUID) (*comObject, error) {
	var media *comObject
	if err := apiHR(mfplat, "MFCreateMediaType", ptr(&media)); err != nil {
		return nil, err
	}
	err := media.method(24, ptr(&MF_MT_MAJOR_TYPE), ptr(major))
	if err == nil {
		err = media.method(24, ptr(&MF_MT_SUBTYPE), ptr(format))
	}
	if err != nil {
		media.release()
		return nil, err
	}
	return media, nil
}

type mp4Writer struct {
	config                 movieConfig
	sink                   *comObject
	videoID, audioID       uint32
	sampleProc, bufferProc proc
}

func (w *mp4Writer) videoStream() error {
	c := w.config
	x, y := c.size.X, c.size.Y
	out, err := newType(&MFMediaType_Video, &MFVideoFormat_H264)
	if err != nil {
		return err
	}
	defer out.release()
	in, err := newType(&MFMediaType_Video, &MFVideoFormat_NV12)
	if err != nil {
		return err
	}
	defer in.release()
	for _, m := range []*comObject{out, in} {
		if err = m.ratio(&MF_MT_FRAME_SIZE, x, y); err != nil {
			return err
		}
		if err = m.ratio(&MF_MT_FRAME_RATE, c.fps, 1); err != nil {
			return err
		}
		if err = m.ratio(&MF_MT_PIXEL_ASPECT_RATIO, 1, 1); err != nil {
			return err
		}
		if err = m.set(&MF_MT_INTERLACE_MODE, 2); err != nil {
			return err
		}
	}
	bitrate := clamp(x*y*c.fps/8, 800000, 10000000)
	if err = out.fields(property{&MF_MT_AVG_BITRATE, bitrate}, property{&MF_MT_MPEG2_PROFILE, 77}); err != nil {
		return err
	}
	if err = in.set(&MF_MT_DEFAULT_STRIDE, x); err != nil {
		return err
	}
	if err = w.sink.method(3, out, ptr(&w.videoID)); err != nil {
		return err
	}
	return w.sink.method(4, w.videoID, in, 0)
}
func (w *mp4Writer) audioStream() error {
	out, err := newType(&MFMediaType_Audio, &MFAudioFormat_AAC)
	if err != nil {
		return err
	}
	defer out.release()
	in, err := newType(&MFMediaType_Audio, &MFAudioFormat_PCM)
	if err != nil {
		return err
	}
	defer in.release()
	for _, m := range []*comObject{out, in} {
		if err = m.fields(property{&MF_MT_AUDIO_NUM_CHANNELS, 2}, property{&MF_MT_AUDIO_SAMPLES_PER_SECOND, audioRate}, property{&MF_MT_AUDIO_BITS_PER_SAMPLE, 16}); err != nil {
			return err
		}
	}
	if err = out.fields(property{&MF_MT_AUDIO_AVG_BYTES_PER_SECOND, 16000}, property{&MF_MT_AAC_PAYLOAD_TYPE, 0}); err != nil {
		return err
	}
	if err = in.fields(property{&MF_MT_AUDIO_AVG_BYTES_PER_SECOND, audioRate * 4}, property{&MF_MT_AUDIO_BLOCK_ALIGNMENT, 4}); err != nil {
		return err
	}
	if err = w.sink.method(3, out, ptr(&w.audioID)); err != nil {
		return err
	}
	return w.sink.method(4, w.audioID, in, 0)
}
func startMP4(path string, c movieConfig, hardware bool) (*mp4Writer, error) {
	w := &mp4Writer{config: c, sampleProc: mfplat.NewProc("MFCreateSample"), bufferProc: mfplat.NewProc("MFCreateMemoryBuffer")}
	if err := w.sampleProc.Find(); err != nil {
		return nil, err
	}
	if err := w.bufferProc.Find(); err != nil {
		return nil, err
	}
	var attrs *comObject
	if hardware {
		if err := apiHR(mfplat, "MFCreateAttributes", ptr(&attrs), 1); err != nil {
			return nil, err
		}
		defer attrs.release()
		if err := attrs.set(&MF_READWRITE_ENABLE_HARDWARE_TRANSFORMS, 1); err != nil {
			return nil, err
		}
	}
	err := apiHR(mfwrite, "MFCreateSinkWriterFromURL", path, 0, uintptr(unsafe.Pointer(attrs)), ptr(&w.sink))
	if err == nil {
		err = w.videoStream()
	}
	if err == nil && c.hasAudio() {
		err = w.audioStream()
	}
	if err == nil {
		err = w.sink.method(5)
	}
	if err != nil {
		w.sink.release()
		return nil, err
	}
	return w, nil
}
func (w *mp4Writer) write(index uint32, start, duration int64, data []byte, video bool) error {
	n := len(data)
	if video {
		n = w.config.size.X * w.config.size.Y * 3 / 2
	}
	var sample, mem *comObject
	if err := checkHR("MFCreateMemoryBuffer", invoke(w.bufferProc, n, ptr(&mem))); err != nil {
		return err
	}
	defer mem.release()
	var dst *byte
	if err := mem.method(3, ptr(&dst), 0, 0); err != nil {
		return err
	}
	out := unsafe.Slice(dst, n)
	if video {
		toNV12(out, data, w.config.size.X, w.config.size.Y)
	} else {
		copy(out, data)
	}
	if err := mem.method(4); err != nil {
		return err
	}
	if err := mem.method(6, n); err != nil {
		return err
	}
	if err := checkHR("MFCreateSample", invoke(w.sampleProc, ptr(&sample))); err != nil {
		return err
	}
	defer sample.release()
	if err := sample.method(42, mem); err != nil {
		return err
	}
	if err := sample.method(36, start); err != nil {
		return err
	}
	if err := sample.method(38, duration); err != nil {
		return err
	}
	return w.sink.method(6, index, sample)
}
func (w *mp4Writer) video(p []byte, i int64) error {
	fps := int64(w.config.fps)
	at := i * 10000000 / fps
	return w.write(w.videoID, at, (i+1)*10000000/fps-at, p, true)
}
func (w *mp4Writer) audio(p []byte, first int64) error {
	at := first * 10000000 / audioRate
	return w.write(w.audioID, at, (first+int64(len(p)/4))*10000000/audioRate-at, p, false)
}
func (w *mp4Writer) finish() error { defer w.sink.release(); return w.sink.method(11) }
