package voice

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// hfWhisper writes a tiny Whisper model the way Hugging Face lays one out (config.json,
// vocab.json, model.safetensors), with every tensor a real one has, in a mix of number types.
func hfWhisper(t *testing.T, dir string, d, vocab, layers int) {
	t.Helper()
	cfg := map[string]any{
		"vocab_size": vocab, "max_source_positions": 1500, "d_model": d,
		"encoder_attention_heads": 2, "encoder_layers": layers,
		"decoder_attention_heads": 2, "decoder_layers": layers,
		"num_mel_bins": 128, "max_target_positions": 448, "max_length": 225,
	}
	words := map[string]int{"!": 0, "Ġhello": 1, "à¸Ĺ": 2, "<|endoftext|>": 3}
	for _, f := range []struct {
		name string
		v    any
	}{{"config.json", cfg}, {"vocab.json", words}} {
		b, _ := json.Marshal(f.v)
		if err := os.WriteFile(filepath.Join(dir, f.name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	shapes := map[string][]int64{
		"model.encoder.conv1.weight":           {int64(d), 128, 3},
		"model.encoder.conv1.bias":             {int64(d)},
		"model.encoder.conv2.weight":           {int64(d), int64(d), 3},
		"model.encoder.conv2.bias":             {int64(d)},
		"model.encoder.embed_positions.weight": {1500, int64(d)},
		"model.encoder.layer_norm.weight":      {int64(d)},
		"model.encoder.layer_norm.bias":        {int64(d)},
		"model.decoder.embed_tokens.weight":    {int64(vocab), int64(d)},
		"model.decoder.embed_positions.weight": {448, int64(d)},
		"model.decoder.layer_norm.weight":      {int64(d)},
		"model.decoder.layer_norm.bias":        {int64(d)},
		"proj_out.weight":                      {int64(vocab), int64(d)},
	}
	block := func(prefix string, attn ...string) {
		for _, a := range attn {
			shapes[prefix+a+".k_proj.weight"] = []int64{int64(d), int64(d)}
			for _, p := range []string{"q_proj", "v_proj", "out_proj"} {
				shapes[prefix+a+"."+p+".weight"] = []int64{int64(d), int64(d)}
				shapes[prefix+a+"."+p+".bias"] = []int64{int64(d)}
			}
			shapes[prefix+a+"_layer_norm.weight"] = []int64{int64(d)}
			shapes[prefix+a+"_layer_norm.bias"] = []int64{int64(d)}
		}
		shapes[prefix+"fc1.weight"] = []int64{int64(4 * d), int64(d)}
		shapes[prefix+"fc1.bias"] = []int64{int64(4 * d)}
		shapes[prefix+"fc2.weight"] = []int64{int64(d), int64(4 * d)}
		shapes[prefix+"fc2.bias"] = []int64{int64(d)}
		shapes[prefix+"final_layer_norm.weight"] = []int64{int64(d)}
		shapes[prefix+"final_layer_norm.bias"] = []int64{int64(d)}
	}
	for i := 0; i < layers; i++ {
		block(fmt.Sprintf("model.encoder.layers.%d.", i), "self_attn")
		block(fmt.Sprintf("model.decoder.layers.%d.", i), "self_attn", "encoder_attn")
	}

	index := map[string]any{"__metadata__": map[string]string{"format": "pt"}}
	var data bytes.Buffer
	n := 0
	for name, shape := range shapes {
		count := int64(1)
		for _, s := range shape {
			count *= s
		}
		dtype := []string{"F32", "F16", "BF16"}[n%3]
		n++
		start := data.Len()
		for i := int64(0); i < count; i++ {
			v := float32(math.Sin(float64(i)+float64(n))) / 3
			switch dtype {
			case "F32":
				_ = binary.Write(&data, binary.LittleEndian, math.Float32bits(v))
			case "F16":
				_ = binary.Write(&data, binary.LittleEndian, f32to16(v))
			case "BF16":
				_ = binary.Write(&data, binary.LittleEndian, uint16(math.Float32bits(v)>>16))
			}
		}
		index[name] = map[string]any{"dtype": dtype, "shape": shape, "data_offsets": []int{start, data.Len()}}
	}
	head, _ := json.Marshal(index)
	var file bytes.Buffer
	_ = binary.Write(&file, binary.LittleEndian, uint64(len(head)))
	file.Write(head)
	file.Write(data.Bytes())
	if err := os.WriteFile(filepath.Join(dir, "model.safetensors"), file.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// wantTensors is what whisper.cpp (v1.9.6, whisper_model_load) makes room for, by name: its
// sizes as ggml counts them (fastest first) and whether it's 32-bit (else 16).
func wantTensors(d, vocab, layers int, mels int) map[string]struct {
	ne  []int
	f32 bool
} {
	type spec = struct {
		ne  []int
		f32 bool
	}
	w := map[string]spec{
		"encoder.positional_embedding":   {[]int{d, 1500}, true},
		"encoder.conv1.weight":           {[]int{3, mels, d}, false},
		"encoder.conv1.bias":             {[]int{1, d}, true},
		"encoder.conv2.weight":           {[]int{3, d, d}, false},
		"encoder.conv2.bias":             {[]int{1, d}, true},
		"encoder.ln_post.weight":         {[]int{d}, true},
		"encoder.ln_post.bias":           {[]int{d}, true},
		"decoder.positional_embedding":   {[]int{d, 448}, true},
		"decoder.token_embedding.weight": {[]int{d, vocab}, false},
		"decoder.ln.weight":              {[]int{d}, true},
		"decoder.ln.bias":                {[]int{d}, true},
	}
	block := func(prefix string, attn ...string) {
		w[prefix+"mlp_ln.weight"] = spec{[]int{d}, true}
		w[prefix+"mlp_ln.bias"] = spec{[]int{d}, true}
		w[prefix+"mlp.0.weight"] = spec{[]int{d, 4 * d}, false}
		w[prefix+"mlp.0.bias"] = spec{[]int{4 * d}, true}
		w[prefix+"mlp.2.weight"] = spec{[]int{4 * d, d}, false}
		w[prefix+"mlp.2.bias"] = spec{[]int{d}, true}
		for _, a := range attn {
			w[prefix+a+"_ln.weight"] = spec{[]int{d}, true}
			w[prefix+a+"_ln.bias"] = spec{[]int{d}, true}
			w[prefix+a+".key.weight"] = spec{[]int{d, d}, false}
			for _, p := range []string{"query", "value", "out"} {
				w[prefix+a+"."+p+".weight"] = spec{[]int{d, d}, false}
				w[prefix+a+"."+p+".bias"] = spec{[]int{d}, true}
			}
		}
	}
	for i := 0; i < layers; i++ {
		block(fmt.Sprintf("encoder.blocks.%d.", i), "attn")
		block(fmt.Sprintf("decoder.blocks.%d.", i), "attn", "cross_attn")
	}
	return w
}

// TestConvertHFMakesWhatWhisperCppLoads reads the converted file back the way whisper.cpp's
// loader does and checks every step it checks.
func TestConvertHFMakesWhatWhisperCppLoads(t *testing.T) {
	const d, vocab, layers = 8, 51866, 2
	dir := t.TempDir()
	hfWhisper(t, dir, d, vocab, layers)
	out := filepath.Join(dir, "ggml.bin")
	if err := ConvertHF(dir, out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(out + ".part"); !os.IsNotExist(err) {
		t.Fatal("left the .part file behind")
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	r := bytes.NewReader(b)
	i32 := func() int32 {
		var v int32
		if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
			t.Fatalf("file ends early: %v", err)
		}
		return v
	}

	if i32() != 0x67676d6c {
		t.Fatal("bad magic")
	}
	hp := make([]int32, 11)
	for i := range hp {
		hp[i] = i32()
	}
	want := []int32{vocab, 1500, d, 2, layers, 448, d, 2, layers, 128, 1}
	if fmt.Sprint(hp) != fmt.Sprint(want) {
		t.Fatalf("hparams %v, want %v (n_text_ctx comes from max_target_positions, not max_length)", hp, want)
	}
	if rows, cols := i32(), i32(); rows != 128 || cols != 201 {
		t.Fatalf("mel filters %dx%d, want 128x201", rows, cols)
	}
	filters := make([]float32, 128*201)
	_ = binary.Read(r, binary.LittleEndian, filters)
	sum := 0.0
	for _, f := range filters {
		sum += float64(f)
	}
	if sum <= 0 {
		t.Fatal("mel filters are empty")
	}

	words := map[string]bool{}
	for n := i32(); n > 0; n-- {
		buf := make([]byte, i32())
		_, _ = io.ReadFull(r, buf)
		words[string(buf)] = true
	}
	for _, w := range []string{"!", " hello", "\xe0\xb8\x97", "<|endoftext|>"} {
		if !words[w] {
			t.Errorf("token %q missing; got %v", w, words)
		}
	}

	expect := wantTensors(d, vocab, layers, 128)
	seen := map[string]bool{}
	for r.Len() > 0 {
		nDims, length, ttype := i32(), i32(), i32()
		if nDims < 0 || nDims > 4 || (ttype != 0 && ttype != 1) {
			t.Fatalf("bad tensor header %d %d %d", nDims, length, ttype)
		}
		ne := make([]int, nDims)
		count := 1
		for i := range ne {
			ne[i] = int(i32())
			count *= ne[i]
		}
		name := make([]byte, length)
		_, _ = io.ReadFull(r, name)
		spec, ok := expect[string(name)]
		if !ok {
			t.Fatalf("unknown tensor %q in model file", name)
		}
		got := append([]int{}, ne...)
		for len(got) < len(spec.ne) {
			got = append(got, 1)
		}
		if fmt.Sprint(got) != fmt.Sprint(spec.ne) {
			t.Errorf("%s: shape %v, want %v", name, ne, spec.ne)
		}
		if (ttype == 0) != spec.f32 {
			t.Errorf("%s: type %d, whisper.cpp wants 32-bit=%v", name, ttype, spec.f32)
		}
		size := 2
		if ttype == 0 {
			size = 4
		}
		if _, err := r.Seek(int64(count*size), io.SeekCurrent); err != nil {
			t.Fatal(err)
		}
		seen[string(name)] = true
	}
	if r.Len() != 0 {
		t.Fatal("bytes left over")
	}
	for name := range expect {
		if !seen[name] {
			t.Errorf("%s is missing (whisper.cpp: not all tensors loaded)", name)
		}
	}
}

func TestF32to16RoundsLikeNumpy(t *testing.T) {
	for _, c := range []struct {
		in   float32
		want uint16
	}{
		{0, 0}, {1, 0x3c00}, {-2, 0xc000}, {65504, 0x7bff}, {65520, 0x7c00}, {1e-8, 0},
		{float32(math.Inf(-1)), 0xfc00}, {5.960464477539063e-08, 0x0001}, {2.98e-08, 0x0000},
		{1.0009765625, 0x3c01}, {1.00048828125, 0x3c00}, {1.00146484375, 0x3c02},
	} {
		if got := f32to16(c.in); got != c.want {
			t.Errorf("f32to16(%g) = %#04x, want %#04x", c.in, got, c.want)
		}
		if c.want&0x7c00 != 0x7c00 && f32to16(f16to32(c.want)) != c.want {
			t.Errorf("%#04x doesn't survive a round trip", c.want)
		}
	}
}

func TestGgmlNames(t *testing.T) {
	for in, want := range map[string]string{
		"model.encoder.layers.3.self_attn.k_proj.weight":      "encoder.blocks.3.attn.key.weight",
		"model.decoder.layers.0.encoder_attn.k_proj.weight":   "decoder.blocks.0.cross_attn.key.weight",
		"model.decoder.layers.1.encoder_attn_layer_norm.bias": "decoder.blocks.1.cross_attn_ln.bias",
		"model.encoder.layers.0.fc2.bias":                     "encoder.blocks.0.mlp.2.bias",
		"model.encoder.layer_norm.weight":                     "encoder.ln_post.weight",
		"model.decoder.embed_tokens.weight":                   "decoder.token_embedding.weight",
		"model.encoder.conv1.weight":                          "encoder.conv1.weight",
	} {
		if got, ok := ggmlName(in); !ok || got != want {
			t.Errorf("ggmlName(%s) = %s, want %s", in, got, want)
		}
	}
	if _, ok := ggmlName("proj_out.weight"); ok {
		t.Error("proj_out.weight should be left out")
	}
}
