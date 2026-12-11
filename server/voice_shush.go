package main

// "Shhhh" read aloud: a text-to-speech voice says "shh" as letters (or skips a long
// one as a keyboard mash), so the shush is cut out of the sentence and a real "shhh"
// is made here instead: soft hissing noise, longer the more h's there are, spliced
// between the spoken parts.

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
)

var (
	shushRe     = regexp.MustCompile(`(?i)\bs+h{2,}\b|\bsh\b`)
	shushMarkRe = regexp.MustCompile(`SHUSHMARK(\d+)`)
)

// markShushes swaps each "shhh" for a marker that survives speakable's tidying.
func markShushes(text string) string {
	return shushRe.ReplaceAllStringFunc(text, func(m string) string {
		return " SHUSHMARK" + strconv.Itoa(strings.Count(strings.ToLower(m), "h")) + " "
	})
}

// speakWithShushes reads text with its shush markers as hissing.
func (v *Voice) speakWithShushes(ctx context.Context, text, voice string, speed float64) ([]byte, error) {
	if !shushMarkRe.MatchString(text) {
		return v.Speak(ctx, text, voice, speed)
	}
	var parts [][]byte // WAVs, in order
	rate := 24000
	at := 0
	for _, m := range shushMarkRe.FindAllStringSubmatchIndex(text, -1) {
		if said := strings.TrimSpace(text[at:m[0]]); hasWords(said) {
			wav, err := v.Speak(ctx, said, voice, speed)
			if err != nil {
				return nil, err
			}
			if r, ok := wavRate16Mono(wav); ok {
				rate = r
			} else {
				return v.Speak(ctx, shushMarkRe.ReplaceAllString(text, "shush"), voice, speed) // an odd format: just say it
			}
			parts = append(parts, wav)
		}
		n, _ := strconv.Atoi(text[m[2]:m[3]])
		parts = append(parts, shushWav(rate, n))
		at = m[1]
	}
	if said := strings.TrimSpace(text[at:]); hasWords(said) {
		wav, err := v.Speak(ctx, said, voice, speed)
		if err != nil {
			return nil, err
		}
		if _, ok := wavRate16Mono(wav); !ok {
			return v.Speak(ctx, shushMarkRe.ReplaceAllString(text, "shush"), voice, speed)
		}
		parts = append(parts, wav)
	}
	return joinWavs(rate, parts), nil
}

func hasWords(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool {
		return r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r > 127
	}) >= 0
}

// wavData finds a WAV's sample data; wavRate16Mono its rate, if it's 16-bit mono PCM.
func wavData(b []byte) []byte {
	if len(b) < 12 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil
	}
	for i := 12; i+8 <= len(b); {
		id, size := string(b[i:i+4]), int(binary.LittleEndian.Uint32(b[i+4:i+8]))
		if id == "data" {
			end := min(i+8+size, len(b))
			return b[i+8 : end]
		}
		i += 8 + size + size%2
	}
	return nil
}

func wavRate16Mono(b []byte) (int, bool) {
	if len(b) < 36 || string(b[12:16]) != "fmt " {
		return 0, false
	}
	format, ch, bits := binary.LittleEndian.Uint16(b[20:22]), binary.LittleEndian.Uint16(b[22:24]), binary.LittleEndian.Uint16(b[34:36])
	return int(binary.LittleEndian.Uint32(b[24:28])), format == 1 && ch == 1 && bits == 16
}

// shushWav: a soft "shhh", 0.35 s for "shh" and a little longer for each extra h.
func shushWav(rate, hs int) []byte {
	secs := math.Min(0.35+0.1*float64(max(hs-2, 0)), 1.6)
	n := int(secs * float64(rate))
	pause := rate / 8
	pcm := make([]int16, n+pause)
	rng := rand.New(rand.NewSource(int64(hs)))
	var prev, lp float64
	attack, release := float64(rate)*0.05, float64(rate)*0.12
	for i := 0; i < n; i++ {
		w := rng.Float64()*2 - 1
		hp := w - prev // a little high-pass: the hiss of "sh", not a rumble
		prev = w
		lp += (hp - lp) * 0.55 // and take the harshest top off
		env := 1.0
		if f := float64(i); f < attack {
			env = f / attack
		} else if f > float64(n)-release {
			env = (float64(n) - f) / release
		}
		pcm[i] = int16(math.Max(-1, math.Min(1, lp*0.32*env)) * 32767)
	}
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, pcm)
	return wavFile(rate, buf.Bytes())
}

func wavFile(rate int, data []byte) []byte {
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+len(data)))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(len(data)))
	b.Write(data)
	return b.Bytes()
}

// joinWavs puts 16-bit mono WAVs of one rate end to end.
func joinWavs(rate int, parts [][]byte) []byte {
	var data []byte
	for _, p := range parts {
		data = append(data, wavData(p)...)
	}
	return wavFile(rate, data)
}
