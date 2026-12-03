// Command whatsapp-call links a WhatsApp account and places test calls with
// the go-whatsapp-call library.
//
//	whatsapp-call [-db whatsapp-call.db] link             link this tool as a device (QR in qr.png)
//	whatsapp-call [-db whatsapp-call.db] call <phone> <audio file>
//	whatsapp-call [-db whatsapp-call.db] -text "Halo..." call <phone>   speak text with ElevenLabs
//
// Audio is decoded with ffmpeg to 16 kHz mono.
package main

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	_ "modernc.org/sqlite"

	"github.com/zakiego/go-whatsapp-call/call"
	"github.com/zakiego/go-whatsapp-call/mlow"
)

func main() {
	dbPath := flag.String("db", "whatsapp-call.db", "whatsmeow session database")
	tempo := flag.Float64("tempo", 1.17, "ffmpeg atempo applied to the clip (the working caller used 1.17)")
	ring := flag.Duration("ring", 60*time.Second, "how long to ring")
	text := flag.String("text", "", "speak this with ElevenLabs instead of playing a file")
	voice := flag.String("voice", "EXAVITQu4vr4xnSDxMaL", "ElevenLabs voice ID (default Sarah, a premade voice free plans can use)")
	keyFile := flag.String("elevenlabs-key-file", "", "file holding the ElevenLabs API key (needed with -text)")
	leadIn := flag.Duration("lead-in", 3*time.Second, "pause after the answer, filled with a soft loading sound")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var err error
	switch flag.Arg(0) {
	case "link":
		err = link(ctx, *dbPath)
	case "call":
		audio := flag.Arg(2)
		if *text != "" && flag.NArg() == 2 {
			if *keyFile == "" {
				err = errors.New("-text needs -elevenlabs-key-file")
				break
			}
			audio, err = elevenLabsTTS(ctx, *keyFile, *voice, *text)
			if err != nil {
				break
			}
		} else if flag.NArg() != 3 {
			err = errors.New("usage: whatsapp-call call <phone> <audio file> | whatsapp-call -text \"...\" call <phone>")
			break
		}
		err = placeCall(ctx, *dbPath, flag.Arg(1), audio, *tempo, *ring, *leadIn)
	default:
		err = errors.New("usage: whatsapp-call link | whatsapp-call call <phone> <audio file>")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "whatsapp-call:", err)
		os.Exit(1)
	}
}

func client(ctx context.Context, dbPath string) (*whatsmeow.Client, error) {
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	container := sqlstore.NewWithDB(db, "sqlite", waLog.Noop)
	if err := container.Upgrade(ctx); err != nil {
		return nil, err
	}
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		return nil, err
	}
	return whatsmeow.NewClient(device, waLog.Stdout("whatsmeow", "WARN", false)), nil
}

func link(ctx context.Context, dbPath string) error {
	cli, err := client(ctx, dbPath)
	if err != nil {
		return err
	}
	if cli.Store.ID != nil {
		fmt.Println("already linked as", cli.Store.ID)
		return nil
	}
	qrs, err := cli.GetQRChannel(ctx)
	if err != nil {
		return err
	}
	if err := cli.Connect(); err != nil {
		return err
	}
	defer cli.Disconnect()
	for evt := range qrs {
		switch evt.Event {
		case "code":
			if err := qrcode.WriteFile(evt.Code, qrcode.Medium, 512, "qr.png"); err != nil {
				return err
			}
			fmt.Println("scan qr.png: WhatsApp > Linked devices > Link a device")
		case "success":
			fmt.Println("linked as", cli.Store.ID)
			time.Sleep(3 * time.Second) // let the first sync land
			return nil
		default:
			if evt.Error != nil {
				return evt.Error
			}
			return fmt.Errorf("linking ended: %s", evt.Event)
		}
	}
	return errors.New("linking ended")
}

func placeCall(ctx context.Context, dbPath, phone, audioFile string, tempo float64, ring, leadIn time.Duration) error {
	pcm, err := decode(ctx, audioFile, tempo)
	if err != nil {
		return err
	}
	cli, err := client(ctx, dbPath)
	if err != nil {
		return err
	}
	if cli.Store.ID == nil {
		return errors.New("not linked: run whatsapp-call link first")
	}
	connected := make(chan struct{}, 1)
	cli.AddEventHandler(func(evt any) {
		if _, ok := evt.(*events.Connected); ok {
			select {
			case connected <- struct{}{}:
			default:
			}
		}
	})
	if err := cli.Connect(); err != nil {
		return err
	}
	defer cli.Disconnect()
	select {
	case <-connected:
	case <-time.After(30 * time.Second):
		return errors.New("WhatsApp didn't connect within 30 s")
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	peer := types.NewJID(strings.TrimPrefix(strings.ReplaceAll(phone, " ", ""), "+"), types.DefaultUserServer)
	fmt.Printf("calling %s with %.1fs of audio\n", peer.User, float64(len(pcm))/mlow.SampleRate)
	res, err := call.Play(ctx, cli, peer, pcm, call.Options{
		RingTimeout: ring, Logger: log, LeadIn: leadIn, LeadInSound: loadingSound(leadIn.Seconds()),
		OutroSound: closingSound(), Tail: 500 * time.Millisecond,
	})
	if err != nil {
		return err
	}
	fmt.Printf("call %s: answered=%v played=%s ended by %s %s\n", res.CallID, res.Answered, res.Played, res.EndedBy, res.Reason)
	return nil
}

// decode runs ffmpeg to get 16 kHz mono float PCM.
func decode(ctx context.Context, path string, tempo float64) ([]float32, error) {
	args := []string{"-hide_banner", "-loglevel", "error", "-i", path, "-vn", "-map", "0:a:0", "-ac", "1", "-ar", "16000"}
	if tempo != 1 {
		args = append(args, "-af", fmt.Sprintf("atempo=%g", tempo))
	}
	args = append(args, "-f", "f32le", "pipe:1")
	raw, err := exec.CommandContext(ctx, "ffmpeg", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg: %w", err)
	}
	pcm := make([]float32, len(raw)/4)
	for i := range pcm {
		pcm[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	if len(pcm) == 0 {
		return nil, errors.New("no audio decoded")
	}
	return pcm, nil
}
