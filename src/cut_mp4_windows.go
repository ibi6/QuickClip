//go:build windows && (amd64 || arm64)

package main

import (
	"errors"
	"fmt"
	"unsafe"
)

// Decode only files just finalized by this instance. Never assume video is
// stream 0. The reader selects its NV12 / PCM decoders, and the writer uses
// the same H.264 + AAC settings as the capture. All times are in 100 ns units.
const anyReaderStream = uint32(0xfffffffe)

func streamType(r *comObject, id uint32) (*comObject, error) {
	var t *comObject
	if err := r.method(6, id, ptr(&t)); err != nil {
		return nil, err
	}
	return t, nil
}
func configureDecode(r *comObject, id uint32, c movieConfig) (bool, error) {
	t, err := streamType(r, id)
	if err != nil {
		return false, err
	}
	defer t.release()
	var major winGUID
	if err = t.method(10, ptr(&MF_MT_MAJOR_TYPE), ptr(&major)); err != nil {
		return false, err
	}
	video := major == MFMediaType_Video
	sub := &MFVideoFormat_NV12
	if !video {
		if major != MFMediaType_Audio {
			return false, errors.New("录屏轨道无法识别")
		}
		sub = &MFAudioFormat_PCM
	}
	raw, err := newType(&major, sub)
	if err != nil {
		return false, err
	}
	defer raw.release()
	if !video {
		err = raw.fields(property{&MF_MT_AUDIO_NUM_CHANNELS, 2}, property{&MF_MT_AUDIO_SAMPLES_PER_SECOND, audioRate}, property{&MF_MT_AUDIO_BITS_PER_SAMPLE, 16}, property{&MF_MT_AUDIO_BLOCK_ALIGNMENT, 4}, property{&MF_MT_AUDIO_AVG_BYTES_PER_SECOND, 4 * audioRate})
		if err != nil {
			return false, err
		}
	}
	if err = r.method(4, id, 1); err != nil {
		return false, err
	}
	if err = r.method(7, id, 0, raw); err != nil {
		return false, err
	}
	actual, err := streamType(r, id)
	if err != nil {
		return false, err
	}
	defer actual.release()
	var kind winGUID
	if err = actual.method(10, ptr(&MF_MT_SUBTYPE), ptr(&kind)); err != nil || kind != *sub {
		return false, errors.New("解码像素或音频格式不匹配")
	}
	if video {
		var size int64
		if err = actual.method(8, ptr(&MF_MT_FRAME_SIZE), ptr(&size)); err != nil || size != int64(c.size.X)<<32|int64(c.size.Y) {
			return false, errors.New("解码尺寸不匹配")
		}
	} else {
		for _, kv := range []property{{&MF_MT_AUDIO_BITS_PER_SAMPLE, 16}, {&MF_MT_AUDIO_SAMPLES_PER_SECOND, audioRate}, {&MF_MT_AUDIO_NUM_CHANNELS, 2}} {
			var value uint32
			if err = actual.method(7, ptr(kv.k), ptr(&value)); err != nil || int(value) != kv.v {
				return false, errors.New("音频解码格式不匹配")
			}
		}
	}
	return video, nil
}

type decodedOutput struct {
	writer                         *mp4Writer
	plan                           editPlan
	videoEnd, audioEnd, firstAudio int64
	videoCount                     int
}

func (o *decodedOutput) video(s *comObject, time100 int64) error {
	fps := int64(o.writer.config.fps)
	frame := max(int64(0), (time100*fps+5000000)/10000000)
	dest, keep := o.plan.at(frame, fps/stepsPerSecond)
	if !keep {
		return nil
	}
	pts, end := dest*10000000/fps, (dest+1)*10000000/fps
	if o.videoCount > 0 && end <= o.videoEnd {
		return nil
	}
	if err := s.method(36, pts); err != nil {
		return err
	}
	if err := s.method(38, end-pts); err != nil {
		return err
	}
	if err := o.writer.sink.method(6, o.writer.videoID, s); err != nil {
		return err
	}
	o.videoEnd = end
	o.videoCount++
	return nil
}
func (o *decodedOutput) audio(s *comObject, time100 int64) error {
	var buf *comObject
	if err := s.method(41, ptr(&buf)); err != nil {
		return err
	}
	defer buf.release()
	var p *byte
	var n uint32
	if err := buf.method(3, ptr(&p), 0, ptr(&n)); err != nil {
		return err
	}
	defer buf.method(4)
	if n%4 != 0 || n > 8<<20 || p == nil {
		return errors.New("无效 PCM 数据")
	}
	b := unsafe.Slice(p, int(n))
	// Round to the nearest sample. Decoder priming may produce a packet
	// before zero. Do not shift the entire soundtrack by that packet.
	start := (time100*audioRate + 5000000) / 10000000
	if start < 0 {
		offset := min(-start, int64(n/4))
		b = b[4*offset:]
		start += offset
	}
	if start < o.firstAudio {
		skip := min(o.firstAudio-start, int64(len(b)/4))
		b = b[4*skip:]
		start += skip
	}
	o.firstAudio = max(o.firstAudio, start+int64(len(b)/4))
	return o.plan.audioParts(b, start, func(data []byte, idx int64) error {
		if err := o.writer.audio(data, idx); err != nil {
			return err
		}
		o.audioEnd = idx + int64(len(data)/4)
		return nil
	})
}
func cutMP4(raw, dst string, c movieConfig, plan editPlan, state *editState) (err error) {
	var reader *comObject
	if err = apiHR(mfwrite, "MFCreateSourceReaderFromURL", raw, 0, ptr(&reader)); err != nil {
		return err
	}
	defer reader.release()
	streams := 1
	if c.hasAudio() {
		streams = 2
	}
	var video [2]bool
	vcount := 0
	for i := 0; i < streams; i++ {
		video[i], err = configureDecode(reader, uint32(i), c)
		if err != nil {
			return fmt.Errorf("解码轨道 %d 失败，%w", i+1, err)
		}
		if video[i] {
			vcount++
		}
	}
	if vcount != 1 {
		return errors.New("视频轨道不匹配")
	}
	w, err := startMP4(dst, c, true)
	if err != nil {
		w, err = startMP4(dst, c, false)
	}
	if err != nil {
		return err
	}
	defer func() {
		final := w.finish()
		if err == nil {
			err = final
		}
	}()
	o := decodedOutput{writer: w, plan: plan}
	left := streams
	request := anyReaderStream
	var ended [2]bool
	empty := 0
	for left > 0 {
		if state.cancel.Load() {
			return errEditCanceled
		}
		var id, flags uint32
		var stamp int64
		var sample *comObject
		if err = reader.method(9, request, 0, ptr(&id), ptr(&flags), ptr(&stamp), ptr(&sample)); err != nil {
			return err
		}
		if id >= uint32(streams) || flags&1 != 0 || ended[id] {
			sample.release()
			return errors.New("解码流已中断")
		}
		if sample != nil {
			empty = 0
			if video[id] {
				err = o.video(sample, stamp)
				if err == nil {
					err = state.advance(stamp, int64(plan.total)*2000000)
				}
			} else {
				err = o.audio(sample, stamp)
			}
			sample.release()
			if err != nil {
				return err
			}
		} else {
			empty++
			if empty > 1000 {
				return errors.New("视频解码没有进展")
			}
		}
		if flags&2 != 0 {
			ended[id] = true
			left--
			if left > 0 {
				request = 1 - id
			}
		}
	}
	if o.videoCount == 0 || c.hasAudio() && o.audioEnd == 0 {
		return errors.New("没有可保存的媒体数据")
	}
	return nil
}
