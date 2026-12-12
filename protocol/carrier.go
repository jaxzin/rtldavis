package protocol

import (
	"github.com/jaxzin/rtldavis/dsp"
	"math"
)

// Fit the carrier using noncoherent symbol energy, avoiding the unstable
// adjacent-sample phase ratio at low signal levels. Packet bytes have already
// been restored to their on-air least-significant-bit-first order.
func (p *Parser) carrierError(pkt dsp.Packet) int {
	width := p.Cfg.SymbolLength
	best, bestPower := 0, -1.0
	for offset := -16000; offset <= 16000; offset += 500 {
		var weights [2][]complex128
		for tone := 0; tone < 2; tone++ {
			weights[tone] = make([]complex128, width)
			frequency := -float64(p.Cfg.SampleRate)/4 + float64(offset) + float64(2*tone-1)*float64(p.Cfg.BitRate)/2
			for i := 0; i < width; i++ {
				phase := -2 * math.Pi * frequency * float64(i) / float64(p.Cfg.SampleRate)
				weights[tone][i] = complex(math.Cos(phase), math.Sin(phase))
			}
		}
		power := 0.0
		for symbol := 0; symbol < p.Cfg.PacketSymbols; symbol++ {
			bit := (pkt.Data[symbol/8] >> uint(symbol%8)) & 1
			var sum complex128
			for i, w := range weights[bit] {
				at := 2 * (pkt.Idx + symbol*width + i)
				sample := complex(float64(p.Raw[at])-127.4, float64(p.Raw[at+1])-127.4)
				sum += sample * w
			}
			power += real(sum)*real(sum) + imag(sum)*imag(sum)
		}
		if power > bestPower {
			bestPower = power
			best = offset
		}
	}
	return best
}
