package voice

import (
	"archive/zip"
	"bufio"
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ConvertHF turns a Whisper model in Hugging Face's form (a folder with config.json, vocab.json
// and model.safetensors) into one file in whisper.cpp's ggml form, as whisper.cpp's own
// models/convert-h5-to-ggml.py does (MIT), but with no Python, torch or transformers to install:
// the big matrices in 16-bit floats, the small ones in 32-bit. It's how Setup makes Typhoon
// Whisper, which SCB 10X publishes only for Hugging Face, into something whisper-server can load.
func ConvertHF(dir, out string) error {
	var hp map[string]any
	if err := readJSON(filepath.Join(dir, "config.json"), &hp); err != nil {
		return err
	}
	num := func(k string) (int32, error) {
		v, ok := hp[k].(float64)
		if !ok {
			return 0, fmt.Errorf("config.json has no %s", k)
		}
		return int32(v), nil
	}
	// The decoder's length is its position table's; the script reads max_length first, which some
	// configs set to how long an answer may be instead, and whisper.cpp then refuses the table.
	maxLength, err := num("max_target_positions")
	if err != nil {
		if maxLength, err = num("max_length"); err != nil {
			maxLength = 448
		}
	}
	var head []int32
	for _, k := range []string{"vocab_size", "max_source_positions", "d_model", "encoder_attention_heads", "encoder_layers", "", "d_model", "decoder_attention_heads", "decoder_layers", "num_mel_bins"} {
		if k == "" {
			head = append(head, maxLength)
			continue
		}
		v, err := num(k)
		if err != nil {
			return err
		}
		head = append(head, v)
	}
	nMels := head[len(head)-1]
	filters, rows, cols, err := melFilters(int(nMels))
	if err != nil {
		return err
	}
	var vocab map[string]int
	if err := readJSON(filepath.Join(dir, "vocab.json"), &vocab); err != nil {
		return err
	}
	st, err := openSafetensors(filepath.Join(dir, "model.safetensors"))
	if err != nil {
		return err
	}
	defer st.f.Close()

	tmp := out + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	w := bufio.NewWriterSize(f, 1<<20)
	le := func(v any) { _ = binary.Write(w, binary.LittleEndian, v) }
	le(int32(0x67676d6c)) // "ggml"
	le(head)
	le(int32(1)) // 16-bit
	le([]int32{int32(rows), int32(cols)})
	le(filters)

	// The tokens, in id order, as the bytes they stand for (vocab.json spells bytes as letters,
	// GPT-2's way).
	type tok struct {
		s  string
		id int
	}
	toks := make([]tok, 0, len(vocab))
	for s, id := range vocab {
		toks = append(toks, tok{s, id})
	}
	sort.Slice(toks, func(i, j int) bool { return toks[i].id < toks[j].id })
	dec := byteDecoder()
	le(int32(len(toks)))
	for _, t := range toks {
		var b []byte
		for _, r := range t.s {
			c, ok := dec[r]
			if !ok {
				return fmt.Errorf("vocab.json: %q isn't a byte-level token", t.s)
			}
			b = append(b, c)
		}
		le(int32(len(b)))
		_, _ = w.Write(b)
	}

	for _, name := range st.names {
		ggml, ok := ggmlName(name)
		if !ok {
			continue
		}
		t := st.tensors[name]
		data, err := st.floats(t)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		shape := squeeze(t.Shape)
		if ggml == "encoder.conv1.bias" || ggml == "encoder.conv2.bias" {
			shape = []int64{shape[0], 1}
		}
		// The small ones stay in 32-bit, after a trip through 16 as the script does.
		small := len(shape) < 2 || ggml == "encoder.conv1.bias" || ggml == "encoder.conv2.bias" ||
			ggml == "encoder.positional_embedding" || ggml == "decoder.positional_embedding"
		ftype := int32(1)
		if small {
			ftype = 0
		}
		le([]int32{int32(len(shape)), int32(len(ggml)), ftype})
		for i := len(shape) - 1; i >= 0; i-- {
			le(int32(shape[i]))
		}
		_, _ = w.WriteString(ggml)
		buf := make([]byte, 0, len(data)*4)
		for _, v := range data {
			h := f32to16(v)
			if small {
				buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(f16to32(h)))
			} else {
				buf = binary.LittleEndian.AppendUint16(buf, h)
			}
		}
		if _, err := w.Write(buf); err != nil {
			return err
		}
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, out)
}

func readJSON(path string, into any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, into); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return nil
}

//go:embed assets/mel_filters.npz
var melNPZ []byte

var npyShape = regexp.MustCompile(`'shape':\s*\((\d+),\s*(\d+)\)`)

// melFilters is OpenAI's mel filterbank for n mel bins (80 or 128), out of mel_filters.npz.
func melFilters(n int) ([]float32, int, int, error) {
	z, err := zip.NewReader(bytes.NewReader(melNPZ), int64(len(melNPZ)))
	if err != nil {
		return nil, 0, 0, err
	}
	rc, err := z.Open(fmt.Sprintf("mel_%d.npy", n))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("no mel filters for %d bins", n)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil || len(b) < 10 || string(b[1:6]) != "NUMPY" {
		return nil, 0, 0, errors.New("mel_filters.npz is broken")
	}
	hl := int(binary.LittleEndian.Uint16(b[8:10]))
	header := string(b[10 : 10+hl])
	m := npyShape.FindStringSubmatch(header)
	if m == nil || !strings.Contains(header, "'<f4'") {
		return nil, 0, 0, errors.New("mel_filters.npz isn't 32-bit floats")
	}
	rows, _ := strconv.Atoi(m[1])
	cols, _ := strconv.Atoi(m[2])
	raw := b[10+hl:]
	if len(raw) != rows*cols*4 {
		return nil, 0, 0, errors.New("mel_filters.npz is the wrong size")
	}
	out := make([]float32, rows*cols)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	return out, rows, cols, nil
}

// byteDecoder undoes GPT-2's spelling of bytes as printable letters.
func byteDecoder() map[rune]byte {
	var bs []int
	for _, r := range [][2]int{{'!', '~'}, {'¡', '¬'}, {'®', 'ÿ'}} {
		for b := r[0]; b <= r[1]; b++ {
			bs = append(bs, b)
		}
	}
	in := map[int]bool{}
	for _, b := range bs {
		in[b] = true
	}
	dec := map[rune]byte{}
	for _, b := range bs {
		dec[rune(b)] = byte(b)
	}
	n := 0
	for b := 0; b < 256; b++ {
		if !in[b] {
			dec[rune(256+n)] = byte(b)
			n++
		}
	}
	return dec
}

// ggmlName is the name whisper.cpp gives a Hugging Face tensor, as the script maps them; false
// for the one it leaves out (proj_out, which is the token embedding again).
func ggmlName(name string) (string, bool) {
	if name == "proj_out.weight" {
		return "", false
	}
	nn := strings.Split(name, ".")
	if nn[0] == "model" {
		nn = nn[1:]
	}
	if len(nn) > 4 && nn[1] == "layers" {
		nn[1] = "blocks"
		mid := strings.Join(nn[3:len(nn)-1], ".")
		var mapped string
		if mid == "encoder_attn.k_proj" {
			mapped = "cross_attn.key"
		} else if mid == "self_attn.k_proj" {
			mapped = "attn.key"
		} else if m, ok := convMap[mid]; ok {
			mapped = m
		} else {
			mapped = mid
		}
		return strings.Join(append(append(append([]string{}, nn[:3]...), mapped), nn[len(nn)-1]), "."), true
	}
	joined := strings.Join(nn, ".")
	if m, ok := convMap[joined]; ok {
		return m, true
	}
	return joined, true
}

var convMap = map[string]string{
	"self_attn.q_proj":               "attn.query",
	"self_attn.v_proj":               "attn.value",
	"self_attn.out_proj":             "attn.out",
	"self_attn_layer_norm":           "attn_ln",
	"encoder_attn.q_proj":            "cross_attn.query",
	"encoder_attn.v_proj":            "cross_attn.value",
	"encoder_attn.out_proj":          "cross_attn.out",
	"encoder_attn_layer_norm":        "cross_attn_ln",
	"fc1":                            "mlp.0",
	"fc2":                            "mlp.2",
	"final_layer_norm":               "mlp_ln",
	"encoder.layer_norm.bias":        "encoder.ln_post.bias",
	"encoder.layer_norm.weight":      "encoder.ln_post.weight",
	"encoder.embed_positions.weight": "encoder.positional_embedding",
	"decoder.layer_norm.bias":        "decoder.ln.bias",
	"decoder.layer_norm.weight":      "decoder.ln.weight",
	"decoder.embed_positions.weight": "decoder.positional_embedding",
	"decoder.embed_tokens.weight":    "decoder.token_embedding.weight",
}

func squeeze(shape []int64) []int64 {
	var out []int64
	for _, d := range shape {
		if d != 1 {
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		out = []int64{1}
	}
	return out
}

// safetensors is a .safetensors file: a JSON index, then the tensors' bytes.
type safetensors struct {
	f       *os.File
	base    int64
	names   []string
	tensors map[string]stTensor
}

type stTensor struct {
	Dtype   string   `json:"dtype"`
	Shape   []int64  `json:"shape"`
	Offsets [2]int64 `json:"data_offsets"`
}

func openSafetensors(path string) (*safetensors, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	var n uint64
	if err := binary.Read(f, binary.LittleEndian, &n); err != nil || n > 100<<20 {
		f.Close()
		return nil, errors.New("model.safetensors is broken")
	}
	head := make([]byte, n)
	if _, err := io.ReadFull(f, head); err != nil {
		f.Close()
		return nil, err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(head, &raw); err != nil {
		f.Close()
		return nil, fmt.Errorf("model.safetensors: %w", err)
	}
	st := &safetensors{f: f, base: 8 + int64(n), tensors: map[string]stTensor{}}
	for name, msg := range raw {
		if name == "__metadata__" {
			continue
		}
		var t stTensor
		if err := json.Unmarshal(msg, &t); err != nil {
			f.Close()
			return nil, fmt.Errorf("model.safetensors, %s: %w", name, err)
		}
		st.tensors[name] = t
		st.names = append(st.names, name)
	}
	sort.Strings(st.names)
	return st, nil
}

// floats reads a tensor as 32-bit floats, whatever it's stored as.
func (st *safetensors) floats(t stTensor) ([]float32, error) {
	size := t.Offsets[1] - t.Offsets[0]
	b := make([]byte, size)
	if _, err := st.f.ReadAt(b, st.base+t.Offsets[0]); err != nil {
		return nil, err
	}
	var out []float32
	switch t.Dtype {
	case "F32":
		out = make([]float32, size/4)
		for i := range out {
			out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
		}
	case "F16":
		out = make([]float32, size/2)
		for i := range out {
			out[i] = f16to32(binary.LittleEndian.Uint16(b[i*2:]))
		}
	case "BF16":
		out = make([]float32, size/2)
		for i := range out {
			out[i] = math.Float32frombits(uint32(binary.LittleEndian.Uint16(b[i*2:])) << 16)
		}
	default:
		return nil, fmt.Errorf("can't read %s", t.Dtype)
	}
	n := int64(1)
	for _, d := range t.Shape {
		n *= d
	}
	if int64(len(out)) != n {
		return nil, errors.New("its size doesn't match its shape")
	}
	return out, nil
}

// f32to16 rounds a float to IEEE half precision, to the nearest even as numpy does.
func f32to16(f float32) uint16 {
	b := math.Float32bits(f)
	sign := uint16(b>>16) & 0x8000
	exp := int32(b>>23) & 0xff
	man := b & 0x7fffff
	switch {
	case exp == 0xff: // inf or nan
		if man != 0 {
			return sign | 0x7e00
		}
		return sign | 0x7c00
	case exp-127+15 >= 0x1f: // too big
		return sign | 0x7c00
	case exp-127+15 <= 0: // subnormal or zero
		e := exp - 127 + 15
		if e < -10 {
			return sign
		}
		man |= 0x800000
		shift := uint32(14 - e)
		half := man >> shift
		rem := man & (1<<shift - 1)
		mid := uint32(1) << (shift - 1)
		if rem > mid || (rem == mid && half&1 == 1) {
			half++
		}
		return sign | uint16(half)
	}
	e := uint32(exp - 127 + 15)
	half := e<<10 | man>>13
	rem := man & 0x1fff
	if rem > 0x1000 || (rem == 0x1000 && half&1 == 1) {
		half++ // a carry into the exponent is still right, up to infinity
	}
	return sign | uint16(half)
}

func f16to32(h uint16) float32 {
	sign := uint32(h&0x8000) << 16
	exp := uint32(h>>10) & 0x1f
	man := uint32(h & 0x3ff)
	switch {
	case exp == 0 && man == 0:
		return math.Float32frombits(sign)
	case exp == 0: // subnormal
		for man&0x400 == 0 {
			man <<= 1
			exp--
		}
		exp++
		man &= 0x3ff
	case exp == 0x1f:
		return math.Float32frombits(sign | 0x7f800000 | man<<13)
	}
	return math.Float32frombits(sign | (exp+127-15)<<23 | man<<13)
}
