`mel_filters.npz` is OpenAI Whisper's mel filterbank (`whisper/assets/mel_filters.npz` in
github.com/openai/whisper, MIT License, Copyright (c) 2022 OpenAI), which every Whisper model in
ggml form carries. `convert.go` reads it to turn a Hugging Face Whisper model into whisper.cpp's.
