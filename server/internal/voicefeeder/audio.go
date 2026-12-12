package voicefeeder

import (
	"encoding/binary"
	"fmt"
	"math"
)

// AudioStats are cheap, deterministic health measurements of a WAV master.
type AudioStats struct {
	DurationMS    int     `json:"durationMs"`
	SampleRate    int     `json:"sampleRate"`
	PeakDBFS      float64 `json:"peakDbfs"`
	RMSDBFS       float64 `json:"rmsDbfs"`
	ClippingRatio float64 `json:"clippingRatio"`
	SilenceRatio  float64 `json:"silenceRatio"`
	// LongestSilenceMS catches a render that stalls mid-script.
	LongestSilenceMS int `json:"longestSilenceMs"`
}

// Health maps the stats to 0..1. Each penalty is tied to a failure a
// listener would hear: clipping (distortion), long dead air (a stalled
// render), mostly silence (a broken render) and a level far too low.
func (a *AudioStats) Health() float64 {
	s := 1.0
	if a.ClippingRatio > 0.001 {
		s -= math.Min(0.4, a.ClippingRatio*40)
	}
	if a.SilenceRatio > 0.35 {
		s -= math.Min(0.4, (a.SilenceRatio-0.35)*1.5)
	}
	if a.LongestSilenceMS > 2500 {
		s -= math.Min(0.3, float64(a.LongestSilenceMS-2500)/10000)
	}
	if a.RMSDBFS < -40 {
		s -= 0.2
	}
	return clamp01(s)
}

// Summary is a one-line description for the run log.
func (a *AudioStats) Summary() string {
	return fmt.Sprintf("peak %.1f dBFS, level %.1f dBFS, clipping %.2f%%, silence %.0f%%, longest pause %.1fs",
		a.PeakDBFS, a.RMSDBFS, 100*a.ClippingRatio, 100*a.SilenceRatio, float64(a.LongestSilenceMS)/1000)
}

// AnalyzeWAV measures a RIFF/WAVE file with 16-bit PCM or 32-bit float
// samples. It returns false for anything else rather than guessing.
func AnalyzeWAV(b []byte) (*AudioStats, bool) {
	if len(b) < 12 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil, false
	}
	var format, channels, bits uint16
	var rate uint32
	var data []byte
	for p := 12; p+8 <= len(b); {
		id := string(b[p : p+4])
		size := int(binary.LittleEndian.Uint32(b[p+4 : p+8]))
		body := p + 8
		end := body + size
		if size < 0 || end > len(b) {
			end = len(b) // tolerate a streamed header with an unknown size
		}
		switch id {
		case "fmt ":
			if end-body < 16 {
				return nil, false
			}
			format = binary.LittleEndian.Uint16(b[body:])
			channels = binary.LittleEndian.Uint16(b[body+2:])
			rate = binary.LittleEndian.Uint32(b[body+4:])
			bits = binary.LittleEndian.Uint16(b[body+14:])
			if format == 0xFFFE && end-body >= 26 { // WAVE_FORMAT_EXTENSIBLE: subformat in the GUID
				format = binary.LittleEndian.Uint16(b[body+24:])
			}
		case "data":
			data = b[body:end]
		}
		p = end + (size & 1)
	}
	if channels == 0 || rate == 0 || len(data) == 0 {
		return nil, false
	}
	var sample func(i int) float64
	var width int
	switch {
	case format == 1 && bits == 16:
		width = 2
		sample = func(i int) float64 { return float64(int16(binary.LittleEndian.Uint16(data[i:]))) / 32768 }
	case format == 3 && bits == 32:
		width = 4
		sample = func(i int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(data[i:]))) }
	default:
		return nil, false
	}
	frame := width * int(channels)
	frames := len(data) / frame
	if frames == 0 {
		return nil, false
	}
	win := int(rate) / 50 // 20 ms windows
	if win == 0 {
		win = 1
	}
	var peak, sumSq float64
	var clipped, silentWins, wins, run, longest int
	var winSq float64
	var winN int
	for i := 0; i < frames; i++ {
		// Mix down to mono for the level and silence measures.
		var m float64
		for c := 0; c < int(channels); c++ {
			v := sample(i*frame + c*width)
			if a := math.Abs(v); a > peak {
				peak = a
			}
			if math.Abs(v) >= 0.999 {
				clipped++
			}
			m += v
		}
		m /= float64(channels)
		sumSq += m * m
		winSq += m * m
		winN++
		if winN == win || i == frames-1 {
			wins++
			if dbfs(math.Sqrt(winSq/float64(winN))) < -50 {
				silentWins++
				run++
				if run > longest {
					longest = run
				}
			} else {
				run = 0
			}
			winSq, winN = 0, 0
		}
	}
	return &AudioStats{
		DurationMS:       int(int64(frames) * 1000 / int64(rate)),
		SampleRate:       int(rate),
		PeakDBFS:         round1(dbfs(peak)),
		RMSDBFS:          round1(dbfs(math.Sqrt(sumSq / float64(frames)))),
		ClippingRatio:    round3(float64(clipped) / float64(frames*int(channels))),
		SilenceRatio:     round3(float64(silentWins) / float64(wins)),
		LongestSilenceMS: longest * 20,
	}, true
}

func dbfs(v float64) float64 {
	if v <= 1e-9 {
		return -180
	}
	return 20 * math.Log10(v)
}
