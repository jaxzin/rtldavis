package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand"
	"testing"
)

// Synthetic radio samples only: no recorded station data or location.
func testSignal(p *Parser, offset int, carrier, amplitude, noise float64, corrupt bool) ([]byte, []byte) {
	payload := []byte{0x80, 3, 17, 0x18, 0x30, 0, 0, 0}
	binary.BigEndian.PutUint16(payload[6:], p.Checksum(payload[:6]))
	if corrupt {
		payload[4] ^= 1
	}
	bits := append([]byte(nil), p.Cfg.PreambleBytes...)
	for _, b := range payload {
		for i := 0; i < 8; i++ {
			bits = append(bits, (b>>i)&1)
		}
	}
	n := offset + len(bits)*p.Cfg.SymbolLength + p.Cfg.BufferLength*2
	n = (n/p.Cfg.BlockSize + 1) * p.Cfg.BlockSize
	raw := make([]byte, n*2)
	rng := rand.New(rand.NewSource(17))
	phase := 0.7
	for i := 0; i < n; i++ {
		re, im := noise*rng.NormFloat64(), noise*rng.NormFloat64()
		b := (i - offset) / p.Cfg.SymbolLength
		if i >= offset && b < len(bits) {
			frequency := -float64(p.Cfg.SampleRate)/4 + carrier + (float64(bits[b])*2-1)*9600
			phase += 2 * math.Pi * frequency / float64(p.Cfg.SampleRate)
			re += amplitude * math.Cos(phase)
			im += amplitude * math.Sin(phase)
		}
		raw[2*i] = byte(math.Max(0, math.Min(255, math.Round(127.4+re))))
		raw[2*i+1] = byte(math.Max(0, math.Min(255, math.Round(127.4+im))))
	}
	return raw, payload
}

func receive(p *Parser, raw []byte) []Message {
	var result []Message
	for i := 0; i < len(raw); i += p.Cfg.BlockSize2 {
		result = append(result, p.Parse(p.Demodulate(raw[i:i+p.Cfg.BlockSize2]))...)
	}
	return result
}

func TestReceiver(t *testing.T) {
	for _, carrier := range []float64{-8000, 0, 8000} {
		for _, amplitude := range []float64{30, 0.8} {
			for _, offset := range []int{0, 1, 499, 511, 512, 1019} {
				t.Run(fmt.Sprintf("carrier=%g/amplitude=%g/offset=%d", carrier, amplitude, offset), func(t *testing.T) {
					p := NewParser(14, "US")
					p.SetHop(0, 0)
					raw, want := testSignal(&p, offset, carrier, amplitude, 0.5, false)
					got := receive(&p, raw)
					if len(got) != 1 || !bytes.Equal(got[0].Data, want) {
						t.Fatalf("got %v packets, want one correct payload", len(got))
					}
					correction := p.freqerrTrChList[0][0][0]
					if math.Abs(float64(correction)-carrier) > 2500 {
						t.Errorf("AFC=%d, want near %g", correction, carrier)
					}
				})
			}
		}
	}
}

func TestReceiverRejectsBadCRCAndNoise(t *testing.T) {
	for _, amplitude := range []float64{0, 30} {
		p := NewParser(14, "US")
		raw, _ := testSignal(&p, 511, 8000, amplitude, 0.5, true)
		if got := receive(&p, raw); len(got) != 0 {
			t.Fatalf("accepted %d invalid packets", len(got))
		}
	}
}

func TestResetDiscardsPartialPacket(t *testing.T) {
	p := NewParser(14, "US")
	raw, _ := testSignal(&p, 0, 8000, 30, 0.5, false)
	p.Demodulate(raw[:p.Cfg.BlockSize2])
	p.Reset()
	if got := receive(&p, raw[p.Cfg.BlockSize2:]); len(got) != 0 {
		t.Fatal("packet survived reset")
	}
}
