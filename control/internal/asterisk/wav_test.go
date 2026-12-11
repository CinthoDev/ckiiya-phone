package asterisk

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func makeWAV(rate, channels, bits int, seconds float64) []byte {
	n := int(float64(rate) * seconds)
	var data bytes.Buffer
	for i := 0; i < n; i++ {
		v := math.Sin(2 * math.Pi * 440 * float64(i) / float64(rate))
		for c := 0; c < channels; c++ {
			switch bits {
			case 16:
				binary.Write(&data, binary.LittleEndian, int16(v*8000))
			case 8:
				data.WriteByte(byte(128 + v*60))
			}
		}
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+data.Len()))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, uint32(16))
	binary.Write(&b, binary.LittleEndian, uint16(1))
	binary.Write(&b, binary.LittleEndian, uint16(channels))
	binary.Write(&b, binary.LittleEndian, uint32(rate))
	binary.Write(&b, binary.LittleEndian, uint32(rate*channels*bits/8))
	binary.Write(&b, binary.LittleEndian, uint16(channels*bits/8))
	binary.Write(&b, binary.LittleEndian, uint16(bits))
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(data.Len()))
	b.Write(data.Bytes())
	return b.Bytes()
}

func TestToTelephoneWAV(t *testing.T) {
	for _, tc := range []struct{ rate, ch, bits int }{{44100, 2, 16}, {16000, 1, 16}, {8000, 1, 8}, {48000, 1, 16}} {
		out, ms, err := ToTelephoneWAV(makeWAV(tc.rate, tc.ch, tc.bits, 2), 60)
		if err != nil {
			t.Fatalf("%+v: %v", tc, err)
		}
		if got := binary.LittleEndian.Uint32(out[24:28]); got != 8000 {
			t.Errorf("%+v: rate %d, want 8000", tc, got)
		}
		if got := binary.LittleEndian.Uint16(out[22:24]); got != 1 {
			t.Errorf("%+v: %d channels, want 1", tc, got)
		}
		if ms < 1900 || ms > 2100 {
			t.Errorf("%+v: duration %d ms, want about 2000", tc, ms)
		}
	}
}

func TestToTelephoneWAVRejects(t *testing.T) {
	if _, _, err := ToTelephoneWAV([]byte("ID3 this is an mp3"), 60); err == nil {
		t.Error("accepted a non-WAV file")
	}
	if _, _, err := ToTelephoneWAV(makeWAV(8000, 1, 16, 5), 2); err == nil {
		t.Error("accepted a recording longer than the limit")
	}
}
