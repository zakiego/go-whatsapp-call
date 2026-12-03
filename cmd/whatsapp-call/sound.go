package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/zakiego/go-whatsapp-call/mlow"
)

// loadingSound is a soft two-note blip every 0.75 s, quiet enough to read as
// "hold on" rather than an alert. 16 kHz mono.
func loadingSound(seconds float64) []float32 {
	n := int(seconds * mlow.SampleRate)
	out := make([]float32, n)
	const period = 0.75
	for i := range out {
		t := float64(i) / mlow.SampleRate
		k := int(t / period)
		local := t - float64(k)*period
		freq := 587.33 // D5
		if k%2 == 1 {
			freq = 783.99 // G5
		}
		env := math.Exp(-7*local) * math.Min(1, local*200) // fast attack, soft decay
		out[i] = float32(0.18 * env * (math.Sin(2*math.Pi*freq*t) + 0.25*math.Sin(4*math.Pi*freq*t)))
	}
	return out
}

// closingSound is a short descending two-note chime (G5 then D5) that says
// "we're done" before the hang-up. 16 kHz mono, about 1.3 s.
func closingSound() []float32 {
	notes := []struct {
		freq, start, length float64
	}{{783.99, 0.15, 0.45}, {587.33, 0.55, 0.75}}
	out := make([]float32, int(1.3*mlow.SampleRate))
	for i := range out {
		t := float64(i) / mlow.SampleRate
		var v float64
		for _, n := range notes {
			if lt := t - n.start; lt >= 0 && lt < n.length {
				gain := math.Exp(-4*lt) * math.Min(1, lt*200)
				v += gain * (math.Sin(2*math.Pi*n.freq*t) + 0.3*math.Sin(4*math.Pi*n.freq*t))
			}
		}
		out[i] = float32(0.2 * v)
	}
	return out
}

// elevenLabsTTS renders text to an mp3 file with ElevenLabs and returns its
// path. The key is read from keyFile so it never shows up in argv.
func elevenLabsTTS(ctx context.Context, keyFile, voiceID, text string) (string, error) {
	key, err := os.ReadFile(keyFile)
	if err != nil {
		return "", fmt.Errorf("ElevenLabs key: %w", err)
	}
	body, _ := json.Marshal(map[string]any{
		"text":     text,
		"model_id": "eleven_multilingual_v2",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.elevenlabs.io/v1/text-to-speech/"+voiceID+"?output_format=mp3_44100_128", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("xi-api-key", strings.TrimSpace(string(key)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	audio, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ElevenLabs: HTTP %d: %.200s", resp.StatusCode, audio)
	}
	path := filepath.Join(os.TempDir(), "whatsapp-call-tts.mp3")
	return path, os.WriteFile(path, audio, 0o600)
}
