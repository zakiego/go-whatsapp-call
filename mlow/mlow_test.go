package mlow

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/zakiego/go-whatsapp-call/internal/capture"
)

func TestEncodeSine(t *testing.T) {
	ctx := context.Background()
	e, err := NewEncoder(ctx, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close(ctx)

	frame := make([]float32, FrameSamples)
	var sizes []int
	for f := range 20 {
		for i := range frame {
			n := f*FrameSamples + i
			frame[i] = float32(0.3 * math.Sin(2*math.Pi*440*float64(n)/SampleRate))
		}
		pkt, err := e.Encode(ctx, frame)
		if err != nil {
			t.Fatal(err)
		}
		if len(pkt) == 0 {
			t.Fatalf("frame %d: empty packet", f)
		}
		sizes = append(sizes, len(pkt))
	}
	t.Logf("packet sizes: %v", sizes)

	silent, err := e.Encode(ctx, make([]float32, FrameSamples))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("silent frame: %d bytes (%x)", len(silent), silent)

	if _, err := e.Encode(ctx, frame[:100]); err == nil {
		t.Fatal("want error for a short frame")
	}
}

// The encoder must produce the exact frames the working Node caller sent for
// the same clip. Needs ffmpeg and the private capture's source clip.
func TestMatchesRealCall(t *testing.T) {
	c := capture.Load(t, "real-call-1")
	clip := filepath.Join("..", "testdata", "private", "msg-twice.mp3")
	if _, err := os.Stat(clip); err != nil {
		t.Skip("no source clip")
	}
	if len(c.OpusPayloads) == 0 {
		t.Skip("capture has no codec payloads")
	}
	// Same decode the Node caller ran, including its speed-up filter.
	raw, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-i", clip,
		"-vn", "-map", "0:a:0", "-ac", "1", "-ar", "16000", "-af", "atempo=1.17", "-f", "f32le", "pipe:1").Output()
	if err != nil {
		t.Skipf("ffmpeg: %v", err)
	}
	pcm := make([]float32, len(raw)/4)
	for i := range pcm {
		pcm[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}

	ctx := context.Background()
	e, err := NewEncoder(ctx, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close(ctx)
	for i, want := range c.OpusPayloads {
		pkt, err := e.Encode(ctx, pcm[i*FrameSamples:(i+1)*FrameSamples])
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(pkt, capture.Hex(t, want)) {
			t.Fatalf("frame %d differs:\n got %x\nwant %s", i, pkt, want)
		}
	}
	t.Logf("%d frames identical", len(c.OpusPayloads))
}
