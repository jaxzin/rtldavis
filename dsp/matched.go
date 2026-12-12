package dsp

import "math"

// Integrate the two FSK tones over a symbol. Three overlapping frequency
// hypotheses cover oscillator error during acquisition; the parser still
// requires a valid packet CRC before accepting a candidate.
func (d *Demodulator) initMatched() {
	n := d.Cfg.BufferLength
	d.matchedIQ = make([]complex128, n)
	d.matchedMix = make([]complex128, n)
	d.matchedPower = make([]float64, n)
	for bank, offset := range []float64{-8000, 0, 8000} {
		for tone := 0; tone < 2; tone++ {
			d.matchedTones[bank][tone] = make([]complex128, n)
			frequency := -float64(d.Cfg.SampleRate)/4 + offset + float64(2*tone-1)*float64(d.Cfg.BitRate)/2
			for i := 0; i < n; i++ {
				phase := -2 * math.Pi * frequency * float64(i) / float64(d.Cfg.SampleRate)
				d.matchedTones[bank][tone][i] = complex(math.Cos(phase), math.Sin(phase))
			}
		}
	}
	d.Reset()
}

func (d *Demodulator) demodulateMatched() []Packet {
	d.lut.Execute(d.Raw, d.matchedIQ)
	var packets []Packet
	seen := make(map[string]bool)
	width := d.Cfg.SymbolLength
	for bank := range d.matchedTones {
		for tone := 0; tone < 2; tone++ {
			oscillator := d.matchedTones[bank][tone]
			var sum complex128
			for i, sample := range d.matchedIQ {
				mixed := sample * oscillator[i]
				d.matchedMix[i] = mixed
				sum += mixed
				if i >= width {
					sum -= d.matchedMix[i-width]
				}
				if i < width-1 {
					continue
				}
				start := i - width + 1
				power := real(sum)*real(sum) + imag(sum)*imag(sum)
				if tone == 0 {
					d.matchedPower[start] = power
				} else {
					d.Quantized[start] = 0
					if power > d.matchedPower[start] {
						d.Quantized[start] = 1
					}
				}
			}
		}
		d.Pack(d.Quantized)
		for _, pkt := range d.Slice(d.Search()) {
			key := string(pkt.Data)
			if !seen[key] {
				seen[key] = true
				if !d.previousCandidates[key] {
					packets = append(packets, pkt)
				}
			}
		}
	}
	d.previousCandidates = seen
	return packets
}
