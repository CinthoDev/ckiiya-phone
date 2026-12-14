package asterisk

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// ErrNotWAV is returned for uploads that are not PCM WAV files.
var ErrNotWAV = errors.New("upload a WAV file with PCM audio. To convert another format: sox input.mp3 -r 8000 -c 1 -b 16 output.wav")

// ToTelephoneWAV converts a PCM WAV file (any sample rate, 8/16/24/32-bit,
// mono or stereo) to 8 kHz mono 16-bit, the format Asterisk plays without
// transcoding. It returns the new file and its length in milliseconds.
func ToTelephoneWAV(in []byte, maxSeconds int) ([]byte, int64, error) {
	if len(in) < 44 || string(in[0:4]) != "RIFF" || string(in[8:12]) != "WAVE" {
		return nil, 0, ErrNotWAV
	}
	var (
		format, channels, bits uint16
		rate                   uint32
		data                   []byte
		haveFmt                bool
	)
	for p := 12; p+8 <= len(in); {
		id := string(in[p : p+4])
		size := int(binary.LittleEndian.Uint32(in[p+4 : p+8]))
		body := in[p+8:]
		if size > len(body) {
			size = len(body) // tolerate a truncated or streaming header
		}
		body = body[:size]
		switch id {
		case "fmt ":
			if size < 16 {
				return nil, 0, ErrNotWAV
			}
			format = binary.LittleEndian.Uint16(body[0:2])
			channels = binary.LittleEndian.Uint16(body[2:4])
			rate = binary.LittleEndian.Uint32(body[4:8])
			bits = binary.LittleEndian.Uint16(body[14:16])
			if format == 0xFFFE && size >= 26 { // WAVE_FORMAT_EXTENSIBLE: the sub-format says PCM or not
				format = binary.LittleEndian.Uint16(body[24:26])
			}
			haveFmt = true
		case "data":
			data = body
		}
		p += 8 + size + size%2
	}
	if !haveFmt || data == nil || format != 1 || channels == 0 || channels > 8 || rate < 4000 || rate > 192000 {
		return nil, 0, ErrNotWAV
	}
	if bits != 8 && bits != 16 && bits != 24 && bits != 32 {
		return nil, 0, fmt.Errorf("%d-bit audio is not supported; use 16-bit", bits)
	}
	bps := int(bits) / 8
	frame := bps * int(channels)
	n := len(data) / frame
	if n == 0 {
		return nil, 0, errors.New("the file has no audio")
	}
	if maxSeconds > 0 && n/int(rate) > maxSeconds {
		return nil, 0, fmt.Errorf("the recording is longer than %d seconds", maxSeconds)
	}
	sample := func(i, ch int) float64 {
		o := i*frame + ch*bps
		switch bits {
		case 8:
			return (float64(data[o]) - 128) / 128
		case 16:
			return float64(int16(binary.LittleEndian.Uint16(data[o:]))) / 32768
		case 24:
			v := int32(data[o]) | int32(data[o+1])<<8 | int32(int8(data[o+2]))<<16
			return float64(v) / 8388608
		default:
			return float64(int32(binary.LittleEndian.Uint32(data[o:]))) / 2147483648
		}
	}
	mono := make([]float64, n)
	for i := range mono {
		var sum float64
		for ch := 0; ch < int(channels); ch++ {
			sum += sample(i, ch)
		}
		mono[i] = sum / float64(channels)
	}
	// Resample to 8 kHz. Downsampling averages the source samples each output
	// sample covers (a box filter), which keeps aliasing low enough for speech.
	const out = 8000
	ratio := float64(rate) / out
	m := int(float64(n) / ratio)
	pcm := make([]int16, m)
	for j := 0; j < m; j++ {
		var v float64
		if ratio > 1 {
			lo, hi := int(float64(j)*ratio), int(float64(j+1)*ratio)
			if hi > n {
				hi = n
			}
			for i := lo; i < hi; i++ {
				v += mono[i]
			}
			if hi > lo {
				v /= float64(hi - lo)
			}
		} else {
			x := float64(j) * ratio
			i := int(x)
			f := x - float64(i)
			v = mono[i]
			if i+1 < n {
				v = v*(1-f) + mono[i+1]*f
			}
		}
		if v > 1 {
			v = 1
		} else if v < -1 {
			v = -1
		}
		pcm[j] = int16(v * 32767)
	}
	var b bytes.Buffer
	writeWAVHeader(&b, len(pcm)*2)
	binary.Write(&b, binary.LittleEndian, pcm)
	return b.Bytes(), int64(m) * 1000 / out, nil
}

func writeWAVHeader(w io.Writer, dataLen int) {
	h := make([]byte, 44)
	copy(h[0:], "RIFF")
	binary.LittleEndian.PutUint32(h[4:], uint32(36+dataLen))
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 16)
	binary.LittleEndian.PutUint16(h[20:], 1)
	binary.LittleEndian.PutUint16(h[22:], 1)
	binary.LittleEndian.PutUint32(h[24:], 8000)
	binary.LittleEndian.PutUint32(h[28:], 16000)
	binary.LittleEndian.PutUint16(h[32:], 2)
	binary.LittleEndian.PutUint16(h[34:], 16)
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], uint32(dataLen))
	w.Write(h)
}
