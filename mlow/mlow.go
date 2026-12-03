// Package mlow encodes 16 kHz mono PCM into MLow, the codec WhatsApp calls
// carry.
//
// MLow is an extension of libopus. This package runs a WebAssembly build of
// that libopus fork (libopus.wasm, compiled with Emscripten) through wazero,
// so it needs no cgo and no native library.
//
// The wasm build's provenance and license are not settled; see README.
package mlow

import (
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

//go:embed libopus.wasm
var wasmBinary []byte

const (
	// SampleRate is the PCM rate the encoder takes.
	SampleRate = 16000
	// FrameSamples is one 60 ms MLow frame at SampleRate.
	FrameSamples = SampleRate * 60 / 1000
	// DefaultBitrate is the VBR target the working caller used.
	DefaultBitrate = 25000

	maxPacketBytes = 4000

	applicationVoIP = 2048
	signalAuto      = -1000

	ctlSetBitrate           = 4002
	ctlSetComplexity        = 4010
	ctlSetInbandFEC         = 4012
	ctlSetPacketLossPercent = 4014
	ctlSetDTX               = 4016
	ctlSetSignal            = 4024
	ctlSetUseSMPL           = 4050 // switches the encoder to MLow
)

// Emscripten minifies export names; these are the letters this build uses.
const (
	exportCtors      = "h" // __wasm_call_ctors
	exportCreateEnc  = "i" // oc_create_encoder(rate, channels, application, *err) *enc
	exportDestroyEnc = "j" // oc_destroy_encoder(enc)
	exportEncodeF32  = "l" // oc_encode_float(enc, *pcm, frameSize, *out, maxOut) int
	exportEncoderCtl = "n" // oc_encoder_ctl(enc, request, value) int
	exportGlobalInit = "J" // oc_global_create() int
	exportMalloc     = "N"
	exportFree       = "O"
)

// Options tunes the encoder. The zero value matches the working caller.
type Options struct {
	Bitrate int // bits per second; 0 means DefaultBitrate
}

// Encoder turns 60 ms frames of float PCM into MLow packets. It isn't safe for
// concurrent use.
type Encoder struct {
	rt  wazero.Runtime
	mod api.Module
	mem api.Memory

	encode, destroy, free api.Function

	enc, pcmPtr, outPtr uint32
}

// NewEncoder starts a wasm instance and creates an MLow encoder in it.
func NewEncoder(ctx context.Context, opts Options) (*Encoder, error) {
	if opts.Bitrate == 0 {
		opts.Bitrate = DefaultBitrate
	}
	rt := wazero.NewRuntime(ctx)
	e := &Encoder{rt: rt}
	if err := e.init(ctx, opts); err != nil {
		rt.Close(ctx)
		return nil, err
	}
	return e, nil
}

func (e *Encoder) init(ctx context.Context, opts Options) error {
	compiled, err := e.rt.CompileModule(ctx, wasmBinary)
	if err != nil {
		return fmt.Errorf("mlow: compile: %w", err)
	}
	if err := hostModule(ctx, e.rt, compiled); err != nil {
		return err
	}
	// No start function: Emscripten runs constructors through an export.
	e.mod, err = e.rt.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().WithStartFunctions())
	if err != nil {
		return fmt.Errorf("mlow: instantiate: %w", err)
	}
	e.mem = e.mod.Memory()
	fn := func(name string) api.Function { return e.mod.ExportedFunction(name) }
	e.encode, e.destroy, e.free = fn(exportEncodeF32), fn(exportDestroyEnc), fn(exportFree)

	if _, err := fn(exportCtors).Call(ctx); err != nil {
		return fmt.Errorf("mlow: constructors: %w", err)
	}
	if r, err := fn(exportGlobalInit).Call(ctx); err != nil || (len(r) > 0 && int32(r[0]) < 0) {
		return fmt.Errorf("mlow: global init: %v %v", r, err)
	}

	malloc := fn(exportMalloc)
	alloc := func(n uint32) (uint32, error) {
		r, err := malloc.Call(ctx, uint64(n))
		if err != nil || r[0] == 0 {
			return 0, fmt.Errorf("mlow: malloc(%d) failed: %v", n, err)
		}
		return uint32(r[0]), nil
	}
	errPtr, err := alloc(4)
	if err != nil {
		return err
	}
	r, err := fn(exportCreateEnc).Call(ctx, SampleRate, 1, applicationVoIP, uint64(errPtr))
	if err != nil {
		return fmt.Errorf("mlow: create encoder: %w", err)
	}
	code, _ := e.mem.ReadUint32Le(errPtr)
	e.free.Call(ctx, uint64(errPtr))
	if r[0] == 0 || code != 0 {
		return fmt.Errorf("mlow: create encoder: opus error %d", int32(code))
	}
	e.enc = uint32(r[0])

	// Same settings, same order, as the caller whose audio played.
	ctl := fn(exportEncoderCtl)
	for _, c := range [][2]int32{
		{ctlSetBitrate, int32(opts.Bitrate)},
		{ctlSetComplexity, 9},
		{ctlSetDTX, 1},
		{ctlSetInbandFEC, 0},
		{ctlSetPacketLossPercent, 0},
		{ctlSetSignal, signalAuto},
		{ctlSetUseSMPL, 1},
	} {
		r, err := ctl.Call(ctx, uint64(e.enc), uint64(uint32(c[0])), uint64(uint32(c[1])))
		if err != nil || int32(r[0]) < 0 {
			return fmt.Errorf("mlow: encoder ctl %d=%d: %v %v", c[0], c[1], r, err)
		}
	}

	if e.pcmPtr, err = alloc(FrameSamples * 4); err != nil {
		return err
	}
	e.outPtr, err = alloc(maxPacketBytes)
	return err
}

// Encode encodes one frame of FrameSamples samples in [-1, 1]. With DTX on,
// silent frames can come back very short (a byte or two).
func (e *Encoder) Encode(ctx context.Context, pcm []float32) ([]byte, error) {
	if len(pcm) != FrameSamples {
		return nil, fmt.Errorf("mlow: frame has %d samples, want %d", len(pcm), FrameSamples)
	}
	buf := make([]byte, FrameSamples*4)
	for i, v := range pcm {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
	}
	if !e.mem.Write(e.pcmPtr, buf) {
		return nil, errors.New("mlow: PCM write out of range")
	}
	r, err := e.encode.Call(ctx, uint64(e.enc), uint64(e.pcmPtr), FrameSamples, uint64(e.outPtr), maxPacketBytes)
	if err != nil {
		return nil, fmt.Errorf("mlow: encode: %w", err)
	}
	n := int32(r[0])
	if n < 0 {
		return nil, fmt.Errorf("mlow: encode: opus error %d", n)
	}
	out, ok := e.mem.Read(e.outPtr, uint32(n))
	if !ok {
		return nil, errors.New("mlow: packet read out of range")
	}
	return append([]byte(nil), out...), nil
}

// Close frees the encoder and its wasm instance.
func (e *Encoder) Close(ctx context.Context) error {
	if e.enc != 0 {
		e.destroy.Call(ctx, uint64(e.enc))
		e.enc = 0
	}
	return e.rt.Close(ctx)
}

// hostModule provides the 6 functions the Emscripten build imports from
// module "a". Their letters map to: a _setitimer_js, b
// emscripten_resize_heap, c proc_exit, d _emscripten_runtime_keepalive_clear,
// e fd_write, f _abort_js. Signatures are read from the compiled module so they
// always match.
func hostModule(ctx context.Context, rt wazero.Runtime, compiled wazero.CompiledModule) error {
	b := rt.NewHostModuleBuilder("a")
	for _, def := range compiled.ImportedFunctions() {
		mod, name, _ := def.Import()
		if mod != "a" {
			return fmt.Errorf("mlow: unexpected import module %q", mod)
		}
		var impl api.GoModuleFunc
		switch name {
		case "a", "d": // timers and keepalive: unused by the codec
			impl = func(ctx context.Context, m api.Module, stack []uint64) { zeroResults(stack, def) }
		case "b": // resize_heap(requestedBytes) bool
			impl = func(ctx context.Context, m api.Module, stack []uint64) {
				want := uint32(stack[0])
				mem := m.Memory()
				ok := uint64(0)
				if have := mem.Size(); want <= have {
					ok = 1
				} else if _, grown := mem.Grow((want - have + 65535) / 65536); grown {
					ok = 1
				}
				stack[0] = ok
			}
		case "e": // fd_write(fd, iov, iovcnt, *nwritten): swallow, report all written
			impl = func(ctx context.Context, m api.Module, stack []uint64) {
				iov, cnt, pn := uint32(stack[1]), uint32(stack[2]), uint32(stack[3])
				var total uint32
				for i := range cnt {
					n, _ := m.Memory().ReadUint32Le(iov + i*8 + 4)
					total += n
				}
				m.Memory().WriteUint32Le(pn, total)
				stack[0] = 0
			}
		case "c", "f": // proc_exit, abort
			impl = func(ctx context.Context, m api.Module, stack []uint64) {
				panic(fmt.Sprintf("mlow: wasm called %q (exit or abort)", name))
			}
		default:
			return fmt.Errorf("mlow: unknown import a.%s", name)
		}
		b.NewFunctionBuilder().WithGoModuleFunction(impl, def.ParamTypes(), def.ResultTypes()).Export(name)
	}
	_, err := b.Instantiate(ctx)
	return err
}

func zeroResults(stack []uint64, def api.FunctionDefinition) {
	for i := range def.ResultTypes() {
		stack[i] = 0
	}
}
