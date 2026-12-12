package voicefeeder

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"testing"
)

func TestProgressWeightsEarlierStagesAsDone(t *testing.T) {
	if p := Progress(KindIntake, StageUpload, 0); p != 0 {
		t.Fatalf("start = %v", p)
	}
	if p := Progress(KindIntake, StageReady, 0); p != 100 {
		t.Fatalf("ready = %v", p)
	}
	// Halfway through transcription: upload..segment (25) + 20 of 40 = 45 of 100.
	if p := Progress(KindIntake, StageTranscribe, 0.5); p != 45 {
		t.Fatalf("transcribe 50%% = %v", p)
	}
	if p := Progress(KindScript, StageSynthesize, 0); p != 15 {
		t.Fatalf("script synth start = %v", p)
	}
	if p := Progress(KindScript, Stage("nope"), 0.5); p != 0 {
		t.Fatalf("unknown stage = %v", p)
	}
	// Monotonic along the plan.
	for _, k := range []Kind{KindIntake, KindScript} {
		last := -1.0
		for _, st := range Stages(k) {
			if p := Progress(k, st.Stage, 0); p < last {
				t.Fatalf("%s: progress went backwards at %s", k, st.Stage)
			} else {
				last = p
			}
		}
	}
}

func TestCombineIgnoresUnmeasuredAndGatesVeto(t *testing.T) {
	c := Combine([]Signal{{Name: "a", Score: f(0.9), Weight: 1}, {Name: "b", Weight: 1}})
	// Half the evidence missing: the score stands but the level is capped.
	if c.Score != 0.9 || c.Coverage != 0.5 || c.Level != LevelMedium {
		t.Fatalf("%+v", c)
	}
	c = Combine([]Signal{{Name: "id", Score: f(0), Weight: 0.3, Gate: true}, {Name: "q", Score: f(1), Weight: 0.7}})
	if c.Score != 0 || !c.Vetoed || c.Level != LevelLow {
		t.Fatalf("gate did not veto: %+v", c)
	}
	if c := Combine(nil); c.Score != 0 || c.Level != LevelLow {
		t.Fatalf("empty %+v", c)
	}
}

func lockedProfile() *Profile {
	p := &Profile{VoiceID: "v1", Version: 2, ModelID: "m1", ModelVersion: "zs-1", Engine: "cosyvoice", EngineVersion: "rev-a",
		ReferenceID: "ref1", Style: "reflection", Language: "en", Speed: 1, WordsPerMinute: 150}
	p.Hash = p.ComputeHash()
	return p
}

func TestScriptConfidenceForAConsistentRender(t *testing.T) {
	p := lockedProfile()
	audio := &AudioStats{PeakDBFS: -1, RMSDBFS: -20, SilenceRatio: 0.2, LongestSilenceMS: 900}
	c := ScriptConfidence(ScriptEvidence{Profile: p, ModelID: "m1", EngineVersion: "rev-a", ReferenceID: "ref1",
		ModelScore: 0.86, Words: 150, DurationMS: 60000, Audio: audio})
	// identity 1*.3 + model .86*.25 + pacing 1*.2 + health 1*.15 over .9 measured.
	want := math.Round((0.3+0.86*0.25+0.2+0.15)/0.9*1000) / 1000
	if c.Score != want || c.Level != LevelHigh || c.Vetoed {
		t.Fatalf("score %v want %v: %+v", c.Score, want, c)
	}
	if c.Coverage != 0.9 {
		t.Fatalf("speaker similarity must be reported unmeasured: coverage %v", c.Coverage)
	}
	var sim *Signal
	for i := range c.Signals {
		if c.Signals[i].Name == "speaker_similarity" {
			sim = &c.Signals[i]
		}
	}
	if sim == nil || sim.Score != nil || !strings.Contains(sim.Note, "not measured") {
		t.Fatalf("speaker similarity signal %+v", sim)
	}
}

func TestScriptConfidenceVetoesDriftAndFallback(t *testing.T) {
	p := lockedProfile()
	for name, ev := range map[string]ScriptEvidence{
		"other model":     {Profile: p, ModelID: "m2", EngineVersion: "rev-a", ReferenceID: "ref1"},
		"other revision":  {Profile: p, ModelID: "m1", EngineVersion: "rev-b", ReferenceID: "ref1"},
		"other reference": {Profile: p, ModelID: "m1", EngineVersion: "rev-a", ReferenceID: "ref9"},
		"fallback":        {Profile: p, ModelID: "m1", EngineVersion: "rev-a", ReferenceID: "ref1", FellBack: true},
	} {
		ev.ModelScore, ev.Words, ev.DurationMS = 0.9, 150, 60000
		c := ScriptConfidence(ev)
		if c.Score != 0 || !c.Vetoed {
			t.Fatalf("%s: expected veto, got %+v", name, c)
		}
	}
}

func TestPacingPenalisesRendersFarFromTheMinistersRate(t *testing.T) {
	p := lockedProfile()
	base := ScriptEvidence{Profile: p, ModelID: "m1", EngineVersion: "rev-a", ReferenceID: "ref1", Words: 150}
	pace := func(ms int) float64 {
		e := base
		e.DurationMS = ms
		for _, s := range ScriptConfidence(e).Signals {
			if s.Name == "pacing" {
				return *s.Score
			}
		}
		t.Fatal("no pacing signal")
		return 0
	}
	if v := pace(60000); v != 1 {
		t.Fatalf("on rate %v", v)
	}
	if v := pace(75000); math.Abs(v-0.5) > 1e-9 {
		t.Fatalf("25%% slow %v", v)
	}
	if v := pace(120000); v != 0 {
		t.Fatalf("double length %v", v)
	}
}

func TestProfileHashCoversVoiceButNotPacingBaseline(t *testing.T) {
	a := lockedProfile()
	b := *a
	b.WordsPerMinute = 170
	if a.ComputeHash() != b.ComputeHash() {
		t.Fatal("pacing baseline must not change the voice fingerprint")
	}
	for _, mut := range []func(p *Profile){
		func(p *Profile) { p.ModelID = "x" }, func(p *Profile) { p.EngineVersion = "x" },
		func(p *Profile) { p.ReferenceID = "x" }, func(p *Profile) { p.Style = "preaching" },
		func(p *Profile) { p.Speed = 1.1 }, func(p *Profile) { p.Pitch = 0.5 },
	} {
		c := *a
		mut(&c)
		if c.ComputeHash() == a.Hash {
			t.Fatalf("hash ignores a voice-defining field: %+v", c)
		}
	}
	if d := (*Profile)(nil).Drift("m", "r", "f"); d == "" {
		t.Fatal("no profile must be reported as drift")
	}
}

func TestIntakeConfidence(t *testing.T) {
	c := IntakeConfidence(SegmentEvidence{DurationMS: 100000, KeptMS: 60000, SpeakerConfidence: []float64{0.9, 0.8},
		ASRConfidence: []float64{0.9}, Quality: []float64{0.8}, ReferenceUsed: true})
	if c.Level != LevelHigh || c.Coverage != 1 {
		t.Fatalf("%+v", c)
	}
	// The wrong speaker vetoes the recording however clean the audio is.
	c = IntakeConfidence(SegmentEvidence{DurationMS: 100000, KeptMS: 60000, SpeakerConfidence: []float64{0.2},
		Quality: []float64{1}})
	if !c.Vetoed || c.Score != 0 {
		t.Fatalf("other speaker not vetoed: %+v", c)
	}
	// Nothing measured except duration.
	c = IntakeConfidence(SegmentEvidence{DurationMS: 100000})
	if c.Coverage != 0.15 {
		t.Fatalf("coverage %+v", c)
	}
}

func TestSpeechRateNeedsEnoughSpeech(t *testing.T) {
	if r := SpeechRate(50, 20000); r != 0 {
		t.Fatalf("too little speech %v", r)
	}
	if r := SpeechRate(300, 120000); r != 150 {
		t.Fatalf("rate %v", r)
	}
	if ms := ExpectedDurationMS(150, 0, 0); ms != 60000 {
		t.Fatalf("default rate %v", ms)
	}
}

// wav16 builds a mono 16-bit PCM file from samples in -1..1.
func wav16(rate int, samples []float64) []byte {
	var data bytes.Buffer
	for _, s := range samples {
		v := int16(math.Max(-32768, math.Min(32767, s*32767)))
		binary.Write(&data, binary.LittleEndian, v)
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+data.Len()))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, uint32(16))
	binary.Write(&b, binary.LittleEndian, uint16(1))
	binary.Write(&b, binary.LittleEndian, uint16(1))
	binary.Write(&b, binary.LittleEndian, uint32(rate))
	binary.Write(&b, binary.LittleEndian, uint32(rate*2))
	binary.Write(&b, binary.LittleEndian, uint16(2))
	binary.Write(&b, binary.LittleEndian, uint16(16))
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(data.Len()))
	b.Write(data.Bytes())
	return b.Bytes()
}

func tone(rate int, secs, amp float64) []float64 {
	n := int(float64(rate) * secs)
	out := make([]float64, n)
	for i := range out {
		out[i] = amp * math.Sin(2*math.Pi*220*float64(i)/float64(rate))
	}
	return out
}

func TestAnalyzeWAV(t *testing.T) {
	const rate = 8000
	speech := append(tone(rate, 2, 0.3), make([]float64, rate/2)...) // 2s tone, 0.5s silence
	st, ok := AnalyzeWAV(wav16(rate, speech))
	if !ok {
		t.Fatal("valid PCM16 not parsed")
	}
	if st.DurationMS != 2500 || st.SilenceRatio < 0.19 || st.SilenceRatio > 0.21 || st.LongestSilenceMS != 500 {
		t.Fatalf("%+v", st)
	}
	if st.Health() != 1 {
		t.Fatalf("healthy render scored %v (%s)", st.Health(), st.Summary())
	}

	// A stalled render: long dead air in the middle.
	stalled := append(append(tone(rate, 1, 0.3), make([]float64, 6*rate)...), tone(rate, 1, 0.3)...)
	st, _ = AnalyzeWAV(wav16(rate, stalled))
	if st.LongestSilenceMS != 6000 || st.Health() >= 0.8 {
		t.Fatalf("stall not penalised: %+v health %v", st, st.Health())
	}

	// Clipping.
	st, _ = AnalyzeWAV(wav16(rate, tone(rate, 1, 1.5)))
	if st.ClippingRatio < 0.1 || st.Health() > 0.7 {
		t.Fatalf("clipping not penalised: %+v health %v", st, st.Health())
	}

	for _, bad := range [][]byte{nil, []byte("RIFF-stream-chunk"), []byte("RIFF\x00\x00\x00\x00WAVE")} {
		if _, ok := AnalyzeWAV(bad); ok {
			t.Fatalf("garbage parsed: %q", bad)
		}
	}
}
